package handler

import (
	"fmt"
	"html"
	"strings"
)

// System emails stay in English unless the client asks for Spanish. The
// CarteroPro app sends "lang": "es" or "en" with code and invite requests.
func wantsSpanish(lang string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "es")
}

func loginCodeEmail(spanish bool, code string) (subject, text string) {
	if spanish {
		return "Tu código para entrar a CarteroPro",
			"Tu código para entrar a CarteroPro es " + code + ".\n\nVence en 10 minutos y solo sirve una vez. Si no lo pediste, ignora este correo."
	}
	return "Your Inboxes sign-in code",
		"Your Inboxes sign-in code is " + code + ". It expires in 10 minutes and can be used once. If you did not request it, you can ignore this email."
}

// inviteEmail builds the invitation sent to a new member. orgName and
// inviterName are user-controlled, so they are escaped here.
func inviteEmail(spanish, reminder bool, inviterName, orgName, claimURL string) (subject, body string) {
	org := html.EscapeString(orgName)
	inviter := html.EscapeString(inviterName)
	if spanish {
		if orgName == "" {
			org = "un equipo"
		}
		intro := fmt.Sprintf("Te invitaron a <strong>%s</strong> en CarteroPro.", org)
		if inviterName != "" {
			intro = fmt.Sprintf("<strong>%s</strong> te invitó a <strong>%s</strong> en CarteroPro.", inviter, org)
		}
		subject = fmt.Sprintf("Te invitaron a %s en CarteroPro", orgNameOr(orgName, "un equipo"))
		if reminder {
			subject = "Recordatorio: " + strings.ToLower(subject[:1]) + subject[1:]
		}
		body = fmt.Sprintf("<p>%s</p>"+
			"<p>Para entrar desde el celular, descarga la app CarteroPro, escribe este correo y pon el código de 8 dígitos que te enviaremos.</p>"+
			"<p>¿Prefieres el computador? <a href='%s'>Acepta la invitación en la web</a>.</p>"+
			"<p>La invitación vence en 7 días.</p>", intro, claimURL)
		return subject, body
	}
	if orgName == "" {
		org = "an Inboxes workspace"
	}
	intro := fmt.Sprintf("You've been invited to join <strong>%s</strong> on Inboxes.", org)
	if inviterName != "" {
		intro = fmt.Sprintf("<strong>%s</strong> has invited you to join <strong>%s</strong> on Inboxes.", inviter, org)
	}
	subject = fmt.Sprintf("You're invited to %s on Inboxes", orgNameOr(orgName, "an Inboxes workspace"))
	if reminder {
		subject = "Reminder: " + subject
	}
	return subject, fmt.Sprintf("<p>%s</p><p><a href='%s'>Accept Invitation</a></p>", intro, claimURL)
}

func orgNameOr(name, fallback string) string {
	if name == "" {
		return fallback
	}
	return name
}
