package handler

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/inboxes/backend/internal/store"
)

const loginCodeTTL = 10 * time.Minute

// Compare and optionally consume the same challenge in one operation. Workspace
// selection checks the code first and consumes it when the user picks a workspace.
var checkLoginCode = redis.NewScript(`
if redis.call("GET", KEYS[1]) ~= ARGV[1] then return 0 end
if ARGV[2] == "consume" then redis.call("DEL", KEYS[1]) end
return 1
`)

func (h *AuthHandler) loginCodeMAC(email, code string) string {
	mac := hmac.New(sha256.New, []byte(h.Secret))
	fmt.Fprintf(mac, "login-code\x00%s\x00%s", email, code)
	return hex.EncodeToString(mac.Sum(nil))
}

func (h *AuthHandler) RequestLoginCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	email := normalizeEmail(req.Email)
	if err := validateEmail(email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx := r.Context()
	if h.ResendSvc == nil || !h.ResendSvc.HasSystemKey(ctx) {
		writeError(w, http.StatusServiceUnavailable, "Sign-in email is temporarily unavailable.")
		return
	}
	from := h.ResendSvc.GetSystemFrom(ctx)
	if from == "" || h.RDB == nil {
		writeError(w, http.StatusServiceUnavailable, "Sign-in email is temporarily unavailable.")
		return
	}

	memberships, err := h.Store.GetLoginMemberships(ctx, email)
	canSignIn := len(activeLoginMemberships(memberships, "")) > 0 && (h.StripeKey == "" || memberships[0].EmailVerified)
	// An unexpired invitation also gets a code: entering it accepts the invite.
	if err == nil && (canSignIn || hasPendingInvite(memberships)) {
		if err := h.sendLoginCode(r, email, from); err != nil {
			slog.Error("auth: could not send sign-in code", "error", err)
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "If that email has access, a sign-in code was sent."})
}

func (h *AuthHandler) sendLoginCode(r *http.Request, email, from string) error {
	number, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%08d", number.Int64())
	key := h.loginCodeKey(email)
	digest := h.loginCodeMAC(email, code)
	ctx := r.Context()
	if err := h.RDB.Set(ctx, key, digest, loginCodeTTL).Err(); err != nil {
		return err
	}
	_, err = h.ResendSvc.SystemFetch(ctx, "POST", "/emails", map[string]interface{}{
		"from":    from,
		"to":      []string{email},
		"subject": "Your Inboxes sign-in code",
		"text":    "Your Inboxes sign-in code is " + code + ". It expires in 10 minutes and can be used once. If you did not request it, you can ignore this email.",
	})
	if err != nil {
		checkLoginCode.Run(ctx, h.RDB, []string{key}, digest, "consume")
	}
	return err
}

func (h *AuthHandler) loginCodeKey(email string) string {
	return "auth:login-code:" + h.loginCodeMAC(email, "")

}

func (h *AuthHandler) VerifyLoginCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
		OrgID string `json:"org_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	email := normalizeEmail(req.Email)
	if err := validateEmail(email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := strconv.ParseUint(req.Code, 10, 32); len(req.Code) != 8 || err != nil {
		writeError(w, http.StatusBadRequest, "Enter the 8-digit sign-in code.")
		return
	}
	ctx := r.Context()
	memberships, err := h.Store.GetLoginMemberships(ctx, email)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Invalid or expired sign-in code.")
		return
	}
	pendingInvite := hasPendingInvite(memberships)
	active := activeLoginMemberships(memberships, req.OrgID)
	if !pendingInvite && (len(active) == 0 || (h.StripeKey != "" && !memberships[0].EmailVerified)) {
		writeError(w, http.StatusUnauthorized, "Invalid or expired sign-in code.")
		return
	}
	key := h.loginCodeKey(email)
	digest := h.loginCodeMAC(email, req.Code)
	if !h.checkCode(w, r, key, digest, "check") {
		return
	}

	// The code proves the person owns the address, so it also accepts their
	// pending invitations: invited people sign in without setting a password.
	if pendingInvite {
		if err := h.Store.ActivateInvitedMemberships(ctx, email); err != nil {
			slog.Error("auth: could not accept invite with sign-in code", "error", err)
			writeError(w, http.StatusInternalServerError, "Could not sign in. Try again.")
			return
		}
		slog.Info("auth: invite accepted with sign-in code", "email", email)
		if memberships, err = h.Store.GetLoginMemberships(ctx, email); err != nil {
			writeError(w, http.StatusUnauthorized, "Invalid or expired sign-in code.")
			return
		}
		active = activeLoginMemberships(memberships, req.OrgID)
	}
	if len(active) == 0 {
		writeError(w, http.StatusUnauthorized, "Invalid or expired sign-in code.")
		return
	}

	// Workspace selection reuses the code, so it is consumed only once a
	// single workspace is chosen.
	if len(active) == 1 && !h.checkCode(w, r, key, digest, "consume") {
		return
	}
	h.completeLogin(w, r, email, active)
}

// checkCode compares the stored digest and, in "consume" mode, deletes it.
// It writes the error response and returns false when the code is not valid.
func (h *AuthHandler) checkCode(w http.ResponseWriter, r *http.Request, key, digest, mode string) bool {
	valid, err := checkLoginCode.Run(r.Context(), h.RDB, []string{key}, digest, mode).Int()
	if err != nil {
		slog.Error("auth: could not verify sign-in code", "error", err)
		writeError(w, http.StatusServiceUnavailable, "Code verification is temporarily unavailable.")
		return false
	}
	if valid != 1 {
		writeError(w, http.StatusUnauthorized, "Invalid or expired sign-in code.")
		return false
	}
	return true
}

func hasPendingInvite(memberships []store.LoginMembership) bool {
	for _, membership := range memberships {
		if membership.InvitePending {
			return true
		}
	}
	return false
}
