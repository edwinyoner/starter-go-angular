// Package notify contiene el texto de cada correo del sistema.
//
// Separado de platform/mail (que sabe CÓMO enviar) para que cambiar un texto
// no toque la lógica de envío, y para que los módulos solo digan QUÉ avisar.
//
// Dos tipos de método:
//   - Los que devuelven error se envían y se esperan: la operación depende de
//     ellos (p. ej. reenviar credenciales falla si el correo no sale).
//   - Los que no devuelven nada son avisos en segundo plano.
package notify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/mail"
)

// Recipient se reexporta para que los módulos no importen platform/mail.
type Recipient = mail.Recipient

// BrandSource entrega la marca vigente (nombre, color y logo). La implementa
// el módulo company: así un cambio de nombre o de logo en el panel se refleja
// en el siguiente correo, sin reiniciar la API.
type BrandSource interface {
	Brand(ctx context.Context) mail.Brand
}

// StaticBrand es una marca fija (pruebas, o proyectos sin módulo company).
type StaticBrand mail.Brand

func (b StaticBrand) Brand(context.Context) mail.Brand { return mail.Brand(b) }

type Notifier struct {
	brands BrandSource
	out    *mail.Dispatcher
}

func New(brands BrandSource, out *mail.Dispatcher) *Notifier {
	return &Notifier{brands: brands, out: out}
}

// brand lee la marca vigente. Los avisos en segundo plano no tienen contexto
// de la petición, por eso se usa uno propio (BrandSource pone su límite de tiempo).
func (n *Notifier) brand() mail.Brand { return n.brands.Brand(context.Background()) }

// appName es el nombre visible en asuntos y textos.
func (n *Notifier) appName() string { return n.brand().AppName }

func greeting(to Recipient) string { return "Hola, " + to.Name + ":" }

// hours expresa la vigencia en texto ("24 horas", "1 hora", "30 minutos").
func hours(d time.Duration) string {
	switch h := int(d.Hours()); {
	case h == 1:
		return "1 hora"
	case h > 1:
		return fmt.Sprintf("%d horas", h)
	default:
		return fmt.Sprintf("%d minutos", int(d.Minutes()))
	}
}

func (n *Notifier) send(ctx context.Context, to Recipient, tag string, c mail.Content) error {
	m, err := n.brand().Render(to, tag, c)
	if err != nil {
		return err
	}
	return n.out.Send(ctx, m)
}

func (n *Notifier) async(to Recipient, tag string, c mail.Content) {
	m, err := n.brand().Render(to, tag, c)
	if err != nil {
		return // la plantilla es fija; un error aquí es de programación y lo cubren las pruebas
	}
	n.out.Go(m)
}

// --- Enlaces ---

// Verification envía el enlace para confirmar el correo.
func (n *Notifier) Verification(to Recipient, link string, ttl time.Duration) {
	n.async(to, "verification", mail.Content{
		Subject:    "Verifica tu correo - " + n.appName(),
		Heading:    "Verifica tu correo",
		Greeting:   greeting(to),
		Paragraphs: []string{"Confirma que esta dirección de correo es tuya para poder iniciar sesión en " + n.appName() + "."},
		Action:     &mail.Action{Text: "Verificar correo", URL: link},
		Footnotes: []string{
			"El enlace vence en " + hours(ttl) + " y solo se puede usar una vez.",
			"Si no esperabas este correo, puedes ignorarlo.",
		},
	})
}

// PasswordReset envía el enlace para crear una contraseña nueva.
func (n *Notifier) PasswordReset(to Recipient, link string, ttl time.Duration) {
	n.async(to, "password_reset", mail.Content{
		Subject:    "Restablece tu contraseña - " + n.appName(),
		Heading:    "Restablece tu contraseña",
		Greeting:   greeting(to),
		Paragraphs: []string{"Recibimos una solicitud para restablecer la contraseña de tu cuenta."},
		Action:     &mail.Action{Text: "Crear contraseña nueva", URL: link},
		Footnotes: []string{
			"El enlace vence en " + hours(ttl) + " y solo se puede usar una vez.",
			"Si no lo solicitaste, ignora este correo: tu contraseña no cambiará.",
		},
	})
}

// --- Credenciales (se esperan: si fallan, la operación se revierte) ---

// WelcomeWithCredentials: primer acceso de una cuenta sin verificar. Incluye
// la contraseña y el enlace de verificación (sin verificar no puede entrar).
func (n *Notifier) WelcomeWithCredentials(ctx context.Context, to Recipient, password string, roles []string, link string, ttl time.Duration) error {
	return n.send(ctx, to, "welcome_credentials", mail.Content{
		Subject:  "Bienvenido a " + n.appName() + " - Tus credenciales de acceso",
		Heading:  "Bienvenido a " + n.appName(),
		Greeting: greeting(to),
		Paragraphs: []string{
			"Se creó una cuenta para ti. Estos son tus datos de acceso:",
		},
		Details: []mail.Detail{
			{Label: "Correo", Value: to.Email},
			{Label: "Contraseña", Value: password},
			{Label: "Roles", Value: strings.Join(roles, ", ")},
		},
		Action: &mail.Action{Text: "Verificar correo y activar cuenta", URL: link},
		Footnotes: []string{
			"Antes de iniciar sesión debes verificar tu correo. El enlace vence en " + hours(ttl) + ".",
			"Te recomendamos cambiar la contraseña desde Mi perfil después de entrar.",
		},
	})
}

// NewCredentials: el administrador asignó una contraseña nueva a una cuenta ya verificada.
func (n *Notifier) NewCredentials(ctx context.Context, to Recipient, password, loginURL string) error {
	return n.send(ctx, to, "new_credentials", mail.Content{
		Subject:    "Tu nueva contraseña - " + n.appName(),
		Heading:    "Nueva contraseña de acceso",
		Greeting:   greeting(to),
		Paragraphs: []string{"Un administrador restableció tu contraseña. Tus sesiones anteriores se cerraron."},
		Details: []mail.Detail{
			{Label: "Correo", Value: to.Email},
			{Label: "Contraseña", Value: password},
		},
		Action:    &mail.Action{Text: "Iniciar sesión", URL: loginURL},
		Footnotes: []string{"Te recomendamos cambiarla desde Mi perfil después de entrar."},
	})
}

// --- Avisos ---

func (n *Notifier) EmailVerified(to Recipient, loginURL string) {
	n.async(to, "email_verified", mail.Content{
		Subject:    "Correo verificado - " + n.appName(),
		Heading:    "Correo verificado",
		Greeting:   greeting(to),
		Paragraphs: []string{"Tu correo quedó verificado. Ya puedes iniciar sesión."},
		Action:     &mail.Action{Text: "Iniciar sesión", URL: loginURL},
	})
}

func (n *Notifier) PasswordChanged(to Recipient, at time.Time) {
	n.async(to, "password_changed", mail.Content{
		Subject:  "Tu contraseña fue cambiada - " + n.appName(),
		Heading:  "Contraseña cambiada",
		Greeting: greeting(to),
		Paragraphs: []string{
			"La contraseña de tu cuenta se cambió el " + at.Format("02/01/2006 a las 15:04") + ". Tus sesiones abiertas se cerraron.",
		},
		Footnotes: []string{"Si no fuiste tú, usa \"Olvidé mi contraseña\" de inmediato y avisa al administrador."},
	})
}

// EmailChanged avisa a la dirección ANTERIOR: si alguien tomó la cuenta y
// cambió el correo, el dueño se entera. No se incluye la dirección nueva.
func (n *Notifier) EmailChanged(oldAddress Recipient) {
	n.async(oldAddress, "email_changed", mail.Content{
		Subject:    "El correo de tu cuenta cambió - " + n.appName(),
		Heading:    "Correo de acceso cambiado",
		Greeting:   greeting(oldAddress),
		Paragraphs: []string{"El correo de acceso de tu cuenta se cambió por otro. Esta dirección ya no sirve para iniciar sesión."},
		Footnotes:  []string{"Si no reconoces este cambio, comunícate con el administrador."},
	})
}

func (n *Notifier) AccountActivated(to Recipient, loginURL string) {
	n.async(to, "account_activated", mail.Content{
		Subject:    "Tu cuenta fue activada - " + n.appName(),
		Heading:    "Cuenta activada",
		Greeting:   greeting(to),
		Paragraphs: []string{"Tu cuenta está activa de nuevo. Ya puedes iniciar sesión."},
		Action:     &mail.Action{Text: "Iniciar sesión", URL: loginURL},
	})
}

func (n *Notifier) AccountDeactivated(to Recipient) {
	n.async(to, "account_deactivated", mail.Content{
		Subject:    "Tu cuenta fue desactivada - " + n.appName(),
		Heading:    "Cuenta desactivada",
		Greeting:   greeting(to),
		Paragraphs: []string{"Un administrador desactivó tu cuenta. No podrás iniciar sesión hasta que vuelva a activarse."},
		Footnotes:  []string{"Si crees que es un error, comunícate con el administrador."},
	})
}

func (n *Notifier) RolesChanged(to Recipient, roles []string) {
	n.async(to, "roles_changed", mail.Content{
		Subject:    "Tus roles cambiaron - " + n.appName(),
		Heading:    "Roles actualizados",
		Greeting:   greeting(to),
		Paragraphs: []string{"Un administrador actualizó los roles de tu cuenta. Ahora tienes:"},
		Details:    []mail.Detail{{Label: "Roles", Value: strings.Join(roles, ", ")}},
		Footnotes:  []string{"Si tenías una sesión abierta con un rol que ya no tienes, deberás volver a iniciar sesión."},
	})
}
