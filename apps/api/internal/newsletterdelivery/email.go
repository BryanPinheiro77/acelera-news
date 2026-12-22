package newsletterdelivery

import "html/template"

// Email layout: tables and inline styles, which mail clients render most
// reliably. Colors follow the site's light theme; the wordmark is a PNG on
// white so it stays legible when a client darkens the message.
const emailLayout = `{{define "layout"}}<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="light"><title>{{.Title}}</title></head>
<body style="margin:0;padding:0;background:#f4f7f4;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;">{{.Preheader}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#f4f7f4;">
<tr><td align="center" style="padding:32px 12px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:600px;background:#ffffff;border:1px solid #c5d3cb;border-radius:16px;">
<tr><td style="padding:28px 32px 8px 32px;"><a href="{{.Home}}" style="text-decoration:none;"><img src="{{.Logo}}" width="180" height="30" alt="Acelera News" style="display:block;border:0;width:180px;height:30px;"></a></td></tr>
<tr><td style="padding:16px 32px 32px 32px;font-family:Inter,Arial,Helvetica,sans-serif;color:#142d27;font-size:16px;line-height:1.55;">{{template "content" .}}</td></tr>
</table>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:600px;">
<tr><td style="padding:20px 32px;font-family:Inter,Arial,Helvetica,sans-serif;color:#4f665e;font-size:13px;line-height:1.5;text-align:center;">{{template "footer" .}}<br><a href="{{.Home}}" style="color:#4f665e;">aceleranews.com.br</a> · Sem rastreamento de aberturas ou cliques.</td></tr>
</table>
</td></tr></table>
</body></html>{{end}}`

const confirmationContent = `{{define "content"}}<h1 style="margin:0 0 12px 0;font-size:26px;line-height:1.25;color:#142d27;">Confirme sua inscrição</h1>
<p style="margin:0 0 24px 0;color:#4f665e;">Toda segunda, às 9h de São Paulo, até cinco destaques de tecnologia da semana, em português, com o link para a fonte original.</p>
<table role="presentation" cellpadding="0" cellspacing="0" border="0"><tr><td style="background:#076b57;border-radius:999px;"><a href="{{.Link}}" style="display:inline-block;padding:14px 28px;font-family:Inter,Arial,Helvetica,sans-serif;font-size:16px;font-weight:bold;color:#f2fffa;text-decoration:none;">Confirmar inscrição</a></td></tr></table>
<p style="margin:24px 0 0 0;font-size:14px;color:#4f665e;">O link vale por 24 horas. Se o botão não abrir, copie este endereço no navegador:<br><a href="{{.Link}}" style="color:#076b57;word-break:break-all;">{{.Link}}</a></p>{{end}}
{{define "footer"}}Se você não pediu esta inscrição, ignore este e-mail: nada será enviado.{{end}}`

const editionContent = `{{define "content"}}<p style="margin:0 0 4px 0;font-size:12px;font-weight:bold;letter-spacing:0.08em;text-transform:uppercase;color:#076b57;">Destaques da semana · {{.Date}}</p>
<h1 style="margin:0 0 8px 0;font-size:26px;line-height:1.25;color:#142d27;">O que importou em tecnologia</h1>
<p style="margin:0 0 8px 0;color:#4f665e;">Escolhidos entre as publicações verificadas da semana.</p>
{{range $i, $s := .Stories}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="border-top:1px solid #c5d3cb;margin-top:20px;"><tr>
<td width="44" valign="top" style="padding-top:20px;font-size:20px;font-weight:bold;color:#076b57;">{{printf "%02d" (inc $i)}}</td>
<td valign="top" style="padding-top:20px;">
<h2 style="margin:0 0 8px 0;font-size:19px;line-height:1.35;"><a href="{{$s.ReadingURL}}" style="color:#142d27;text-decoration:none;">{{$s.Title}}</a></h2>
<p style="margin:0 0 10px 0;color:#142d27;">{{$s.Summary}}</p>
<p style="margin:0;font-size:13px;color:#4f665e;">{{$s.SourceName}}{{if $s.Translated}} · <span style="color:#076b57;">Tradução por IA</span>{{end}} · <a href="{{$s.ReadingURL}}" style="color:#076b57;">Ler no site</a> · <a href="{{$s.OriginalURL}}" style="color:#076b57;">Fonte original</a></p>
</td></tr></table>{{end}}{{end}}
{{define "footer"}}Você recebe esta edição porque confirmou sua inscrição na newsletter do Acelera News.<br><a href="{{.Unsubscribe}}" style="color:#4f665e;">Cancelar inscrição</a>{{end}}`

var (
	confirmationEmail = template.Must(template.Must(template.New("confirmation").Parse(emailLayout)).Parse(confirmationContent))
	editionEmail      = template.Must(template.Must(template.New("edition").Funcs(template.FuncMap{"inc": func(i int) int { return i + 1 }}).Parse(emailLayout)).Parse(editionContent))
)

// emailFrame holds the parts every message shares.
type emailFrame struct {
	Title, Preheader, Home, Logo string
}

func frame(base, title, preheader string) emailFrame {
	return emailFrame{Title: title, Preheader: preheader, Home: base, Logo: base + "/brand/acelera-news-email.png"}
}
