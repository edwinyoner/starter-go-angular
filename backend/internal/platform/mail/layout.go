package mail

import (
	"bytes"
	"html/template"
	"regexp"
	"strings"
)

// Brand es la identidad visual de cada proyecto (configurable por entorno).
type Brand struct {
	AppName string
	Color   string // color principal en hex, p. ej. #0B1F3A
	LogoURL string // opcional; si está vacío se muestra el nombre
}

// hexColor valida el color antes de ponerlo en el CSS del correo: un valor
// libre como "red;background:url(...)" inyectaría estilos.
var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// ValidColor indica si el color de marca tiene formato #RRGGBB.
func ValidColor(c string) bool { return hexColor.MatchString(c) }

// Detail es un par etiqueta/valor destacado (p. ej. "Contraseña: ...").
type Detail struct {
	Label string
	Value string
}

// Action es el botón principal del correo.
type Action struct {
	Text string
	URL  string
}

// Content es el contenido de un correo, sin diseño.
type Content struct {
	Subject    string
	Heading    string
	Greeting   string // "Hola, Ana:"
	Paragraphs []string
	Details    []Detail
	Action     *Action
	Footnotes  []string // texto pequeño al final (vigencia, "si no fuiste tú"...)
}

// Render arma las versiones HTML y texto de un correo.
//
// html/template escapa cada valor según dónde aparece (texto, atributo, URL):
// un nombre de usuario con "<script>" se muestra como texto, no se ejecuta.
// Los estilos van en línea porque muchos clientes de correo ignoran <style>.
func (b Brand) Render(to Recipient, tag string, c Content) (Message, error) {
	var html bytes.Buffer
	if err := layout.Execute(&html, struct {
		Brand
		Content
	}{b, c}); err != nil {
		return Message{}, err
	}
	return Message{To: to, Subject: c.Subject, HTML: html.String(), Text: b.text(c), Tag: tag}, nil
}

func (b Brand) text(c Content) string {
	var s strings.Builder
	s.WriteString(b.AppName + "\n\n")
	if c.Greeting != "" {
		s.WriteString(c.Greeting + "\n\n")
	}
	for _, p := range c.Paragraphs {
		s.WriteString(p + "\n\n")
	}
	for _, d := range c.Details {
		s.WriteString(d.Label + ": " + d.Value + "\n")
	}
	if len(c.Details) > 0 {
		s.WriteString("\n")
	}
	if c.Action != nil {
		s.WriteString(c.Action.Text + ":\n" + c.Action.URL + "\n\n")
	}
	for _, f := range c.Footnotes {
		s.WriteString(f + "\n")
	}
	s.WriteString("\nEste es un correo automático, no respondas a este mensaje.\n")
	return s.String()
}

var layout = template.Must(template.New("mail").Parse(`<!DOCTYPE html>
<html lang="es">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.Subject}}</title>
</head>
<body style="margin:0;padding:0;background:#f2f4f7;font-family:Arial,Helvetica,sans-serif;color:#1f2933;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f2f4f7;padding:24px 0;">
<tr><td align="center">
<table role="presentation" width="600" cellpadding="0" cellspacing="0" style="max-width:600px;width:100%;background:#ffffff;border-radius:8px;overflow:hidden;">
<tr><td style="background:{{.Color}};padding:20px 32px;">
{{if .LogoURL}}<img src="{{.LogoURL}}" alt="{{.AppName}}" height="36" style="display:block;border:0;">{{else}}<span style="color:#ffffff;font-size:20px;font-weight:bold;">{{.AppName}}</span>{{end}}
</td></tr>
<tr><td style="padding:32px;">
<h1 style="margin:0 0 16px;font-size:22px;color:{{.Color}};">{{.Heading}}</h1>
{{if .Greeting}}<p style="margin:0 0 16px;font-size:15px;line-height:1.5;">{{.Greeting}}</p>{{end}}
{{range .Paragraphs}}<p style="margin:0 0 16px;font-size:15px;line-height:1.5;">{{.}}</p>{{end}}
{{if .Details}}<table role="presentation" cellpadding="0" cellspacing="0" style="margin:8px 0 20px;background:#f5f7fa;border-radius:6px;width:100%;">
{{range .Details}}<tr><td style="padding:10px 16px;font-size:14px;color:#52606d;width:40%;">{{.Label}}</td><td style="padding:10px 16px;font-size:14px;font-family:Consolas,Menlo,monospace;color:#1f2933;">{{.Value}}</td></tr>{{end}}
</table>{{end}}
{{with .Action}}<table role="presentation" cellpadding="0" cellspacing="0" style="margin:8px 0 24px;"><tr><td style="background:{{$.Color}};border-radius:6px;">
<a href="{{.URL}}" style="display:inline-block;padding:12px 28px;color:#ffffff;text-decoration:none;font-size:15px;font-weight:bold;">{{.Text}}</a>
</td></tr></table>
<p style="margin:0 0 16px;font-size:13px;line-height:1.5;color:#52606d;">Si el botón no funciona, copia este enlace en tu navegador:<br><a href="{{.URL}}" style="color:{{$.Color}};word-break:break-all;">{{.URL}}</a></p>{{end}}
{{range .Footnotes}}<p style="margin:0 0 8px;font-size:13px;line-height:1.5;color:#52606d;">{{.}}</p>{{end}}
</td></tr>
<tr><td style="padding:16px 32px;background:#f5f7fa;font-size:12px;color:#7b8794;">
{{.AppName}}. Este es un correo automático, no respondas a este mensaje.
</td></tr>
</table>
</td></tr>
</table>
</body>
</html>`))
