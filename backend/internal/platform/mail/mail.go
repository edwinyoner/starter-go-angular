// Package mail envía correos transaccionales (verificación, recuperación de
// contraseña, avisos de cuenta).
//
// Piezas:
//   - Sender: el puerto. SMTP para Mailpit y producción; Log para trabajar sin
//     servidor de correo (solo registra que se "envió", nunca el contenido).
//   - Content + Brand: el cuerpo se arma con un diseño único (layout.go), así
//     cada proyecto cambia nombre, color y logo desde el entorno.
//   - Dispatcher: envío en segundo plano para avisos que no deben demorar ni
//     hacer fallar la petición del usuario.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Recipient identifica a quién va el correo. UserID solo se usa en los logs:
// así no se escriben direcciones de correo (datos personales) en ellos.
type Recipient struct {
	UserID int64
	Email  string
	Name   string
}

// Message es un correo listo para enviar.
type Message struct {
	To      Recipient
	Subject string
	HTML    string
	Text    string
	Tag     string // tipo de correo para los logs, p. ej. "verification"
}

// Sender es el puerto de envío.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// TLS admitidos para SMTP.
const (
	TLSNone     = "none"     // sin cifrado: solo para Mailpit en local
	TLSStartTLS = "starttls" // puerto 587: conexión normal que se cifra al inicio
	TLSImplicit = "tls"      // puerto 465: cifrada desde el primer byte
)

// SMTPConfig son los datos del servidor de correo.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	TLS      string
	FromAddr string
	FromName string
	Timeout  time.Duration
}

// SMTP envía por un servidor SMTP real (o Mailpit).
type SMTP struct{ cfg SMTPConfig }

func NewSMTP(cfg SMTPConfig) (*SMTP, error) {
	if _, err := mail.ParseAddress(cfg.FromAddr); err != nil {
		return nil, errors.New("MAIL_FROM no es un correo válido")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	return &SMTP{cfg: cfg}, nil
}

// Send abre una conexión por correo. Para el volumen de un panel
// administrativo es suficiente y evita mantener conexiones que el servidor
// cierra por inactividad.
//
// Paso a paso:
//  1. Conecta con tiempo límite (un SMTP colgado no debe colgar la API).
//  2. Cifra según SMTP_TLS. Con "starttls" se EXIGE que el servidor lo
//     ofrezca: si no, la contraseña viajaría en claro.
//  3. Se autentica solo si hay usuario (Mailpit no lo pide).
//  4. Envía y cierra con QUIT.
func (s *SMTP) Send(ctx context.Context, m Message) error {
	addr, err := mail.ParseAddress(m.To.Email)
	if err != nil {
		return fmt.Errorf("destinatario inválido: %w", err)
	}
	raw, err := s.build(m, addr.Address)
	if err != nil {
		return err
	}

	hostPort := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	tlsCfg := &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	if s.cfg.TLS == TLSImplicit {
		conn, err = (&tls.Dialer{Config: tlsCfg}).DialContext(ctx, "tcp", hostPort)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", hostPort)
	}
	if err != nil {
		return fmt.Errorf("conectando a SMTP: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl) // el plazo cubre toda la conversación, no solo la conexión
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("iniciando SMTP: %w", err)
	}
	defer c.Close()

	if s.cfg.TLS == TLSStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("el servidor SMTP no ofrece STARTTLS")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if s.cfg.Username != "" {
		// PlainAuth se niega a enviar la contraseña sin TLS (salvo a localhost).
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("autenticando en SMTP: %w", err)
		}
	}
	if err := c.Mail(s.cfg.FromAddr); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	if err := c.Rcpt(addr.Address); err != nil {
		return fmt.Errorf("RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("DATA: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("escribiendo correo: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("cerrando DATA: %w", err)
	}
	return c.Quit()
}

// build arma el correo MIME con dos versiones (texto y HTML): los clientes
// que no muestran HTML, y los filtros de spam, prefieren que exista texto.
//
// Las cabeceras se codifican (RFC 2047) y se rechazan saltos de línea: un
// nombre con "\r\nBcc: ..." podría inyectar destinatarios ocultos.
func (s *SMTP) build(m Message, to string) ([]byte, error) {
	for _, v := range []string{m.Subject, m.To.Name, s.cfg.FromName} {
		if strings.ContainsAny(v, "\r\n") {
			return nil, errors.New("cabecera de correo con salto de línea")
		}
	}
	boundary, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	msgID, err := randomToken(16)
	if err != nil {
		return nil, err
	}
	domain := "localhost"
	if i := strings.LastIndex(s.cfg.FromAddr, "@"); i >= 0 {
		domain = s.cfg.FromAddr[i+1:]
	}

	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", (&mail.Address{Name: s.cfg.FromName, Address: s.cfg.FromAddr}).String())
	header("To", (&mail.Address{Name: m.To.Name, Address: to}).String())
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", time.Now().Format(time.RFC1123Z))
	header("Message-ID", "<"+msgID+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")

	part := func(contentType, body string) error {
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + contentType + "; charset=UTF-8\r\n")
		b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
		qp := quotedprintable.NewWriter(&b)
		if _, err := qp.Write([]byte(body)); err != nil {
			return err
		}
		if err := qp.Close(); err != nil {
			return err
		}
		b.WriteString("\r\n")
		return nil
	}
	if err := part("text/plain", m.Text); err != nil {
		return nil, err
	}
	if err := part("text/html", m.HTML); err != nil {
		return nil, err
	}
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes(), nil
}

// Log no envía nada: registra el tipo de correo y el usuario. Nunca el cuerpo,
// porque contiene enlaces de un solo uso o contraseñas.
type Log struct{ log *slog.Logger }

func NewLog(log *slog.Logger) *Log { return &Log{log: log} }

func (l *Log) Send(ctx context.Context, m Message) error {
	l.log.InfoContext(ctx, "correo no enviado (MAIL_DRIVER=log)", "tag", m.Tag, "user_id", m.To.UserID)
	return nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
