package handler

import (
	"strings"
	"testing"
)

func TestInviteEmailLanguage(t *testing.T) {
	subject, body := inviteEmail(true, false, "Mila <b>", "Atlantic & Co", "https://x/claim?token=t")
	if subject != "Te invitaron a Atlantic & Co en CarteroPro" {
		t.Errorf("spanish subject: %q", subject)
	}
	if !strings.Contains(body, "Mila &lt;b&gt;") || !strings.Contains(body, "Atlantic &amp; Co") || !strings.Contains(body, "app CarteroPro") {
		t.Errorf("spanish body not escaped or missing app steps: %s", body)
	}
	subject, _ = inviteEmail(true, true, "", "", "https://x")
	if subject != "Recordatorio: te invitaron a un equipo en CarteroPro" {
		t.Errorf("spanish reminder: %q", subject)
	}
	subject, body = inviteEmail(false, false, "", "Org", "https://x/claim?token=t")
	if subject != "You're invited to Org on Inboxes" || !strings.Contains(body, "Accept Invitation") {
		t.Errorf("english email changed: %q %s", subject, body)
	}
	if subject, _ = inviteEmail(wantsSpanish(""), true, "", "", "https://x"); subject != "Reminder: You're invited to an Inboxes workspace on Inboxes" {
		t.Errorf("default must stay english: %q", subject)
	}
}

func TestLoginCodeEmailLanguage(t *testing.T) {
	if !wantsSpanish("es-CO") || !wantsSpanish(" ES") || wantsSpanish("en") || wantsSpanish("") {
		t.Error("wantsSpanish")
	}
	subject, text := loginCodeEmail(true, "12345678")
	if subject != "Tu código para entrar a CarteroPro" || !strings.Contains(text, "12345678") {
		t.Errorf("spanish code email: %q %q", subject, text)
	}
	if subject, _ = loginCodeEmail(false, "12345678"); subject != "Your Inboxes sign-in code" {
		t.Errorf("english code email: %q", subject)
	}
}
