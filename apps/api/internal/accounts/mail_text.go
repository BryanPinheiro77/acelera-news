package accounts

import (
	"fmt"
	"html"
)

type mailCopy struct {
	subject, intro, codeLabel, linkLabel, validity, ignore string
}

var mailTexts = map[string]map[string]mailCopy{
	mailVerification: {
		"pt-BR": {"Confirme seu e-mail no Acelera News", "Use este código para criar sua conta no Acelera News e escolher sua senha.", "Código", "Ou abra este link", "O código vale por 30 minutos.", "Se você não pediu uma conta, ignore este e-mail. Nada foi criado."},
		"en":    {"Confirm your email for Acelera News", "Use this code to create your Acelera News account and choose your password.", "Code", "Or open this link", "The code is valid for 30 minutes.", "If you did not ask for an account, ignore this email. Nothing was created."},
		"es":    {"Confirma tu correo en Acelera News", "Usa este código para crear tu cuenta de Acelera News y elegir tu contraseña.", "Código", "O abre este enlace", "El código vale durante 30 minutos.", "Si no pediste una cuenta, ignora este correo. No se creó nada."},
	},
	mailPasswordReset: {
		"pt-BR": {"Redefina sua senha do Acelera News", "Use este código para escolher uma nova senha. Ao concluir, todas as sessões abertas são encerradas.", "Código", "Ou abra este link", "O código vale por 15 minutos.", "Se você não pediu, ignore este e-mail. Sua senha continua a mesma."},
		"en":    {"Reset your Acelera News password", "Use this code to choose a new password. When you finish, every open session is signed out.", "Code", "Or open this link", "The code is valid for 15 minutes.", "If you did not ask for this, ignore this email. Your password stays the same."},
		"es":    {"Restablece tu contraseña de Acelera News", "Usa este código para elegir una nueva contraseña. Al terminar, se cierran todas las sesiones abiertas.", "Código", "O abre este enlace", "El código vale durante 15 minutos.", "Si no lo pediste, ignora este correo. Tu contraseña sigue igual."},
	},
}

// renderMail builds the message for a kind and locale. The link carries the
// code in the fragment, which browsers never send to the server.
func renderMail(kind, locale, to, code, site string) Mail {
	c := mailTexts[kind][mailLocale(locale)]
	link := site + "/account/confirm#verify=" + code
	if kind == mailPasswordReset {
		link = site + "/account/reset-password#reset=" + code
	}
	text := fmt.Sprintf("%s\n\n%s: %s\n\n%s: %s\n\n%s\n%s\n\nAcelera News\n", c.intro, c.codeLabel, code, c.linkLabel, link, c.validity, c.ignore)
	e := html.EscapeString
	body := fmt.Sprintf(`<!doctype html><html lang="%s"><body style="font-family:Inter,Arial,sans-serif;color:#111;line-height:1.5">`+
		`<p>%s</p><p>%s:<br><strong style="font-family:monospace;font-size:16px;word-break:break-all">%s</strong></p>`+
		`<p><a href="%s">%s</a></p><p>%s<br>%s</p><p>Acelera News</p></body></html>`,
		e(mailLocale(locale)), e(c.intro), e(c.codeLabel), e(code), e(link), e(c.linkLabel), e(c.validity), e(c.ignore))
	return Mail{To: to, Subject: c.subject, Text: text, HTML: body}
}
