package mail

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/mail"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSMTP(t *testing.T) *SMTP {
	s, err := NewSMTP(SMTPConfig{Host: "localhost", Port: 1025, FromAddr: "no-reply@cliente.test", FromName: "Panel Ñandú"})
	require.NoError(t, err)
	return s
}

func TestBuild(t *testing.T) {
	s := newSMTP(t)
	raw, err := s.build(Message{To: Recipient{Email: "ana@x.com", Name: "Ana"}, Subject: "Verifica tu correo - Panel",
		Text: "hola", HTML: "<p>hola</p>"}, "ana@x.com")
	require.NoError(t, err)

	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	require.NoError(t, err, "el correo debe ser MIME válido")
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "Verifica tu correo - Panel", subject)
	from, err := msg.Header.AddressList("From")
	require.NoError(t, err)
	assert.Equal(t, "Panel Ñandú", from[0].Name, "nombres con tildes se codifican (RFC 2047)")
	assert.Contains(t, msg.Header.Get("Content-Type"), "multipart/alternative")
	assert.Contains(t, msg.Header.Get("Message-ID"), "@cliente.test>")
	body, _ := io.ReadAll(msg.Body)
	assert.Contains(t, string(body), "text/plain")
	assert.Contains(t, string(body), "text/html")
}

func TestBuildRejectsHeaderInjection(t *testing.T) {
	s := newSMTP(t)
	for _, m := range []Message{
		{Subject: "Hola\r\nBcc: espia@x.com"},
		{Subject: "Hola", To: Recipient{Name: "Ana\nBcc: espia@x.com"}},
	} {
		_, err := s.build(m, "ana@x.com")
		assert.Error(t, err)
	}
}

func TestNewSMTPRequiresValidFrom(t *testing.T) {
	_, err := NewSMTP(SMTPConfig{FromAddr: "no es correo"})
	assert.Error(t, err)
}

func TestRender(t *testing.T) {
	b := Brand{AppName: "Panel", Color: "#0B1F3A"}
	m, err := b.Render(Recipient{UserID: 9, Email: "a@x.com", Name: "<script>alert(1)</script>"}, "prueba", Content{
		Subject:  "Asunto",
		Heading:  "Título",
		Greeting: "Hola, <script>alert(1)</script>:",
		Details:  []Detail{{Label: "Contraseña", Value: "Clave@1<b>"}},
		Action:   &Action{Text: "Abrir", URL: "https://panel.test/verify-email?token=abc"},
	})
	require.NoError(t, err)
	assert.Equal(t, "prueba", m.Tag)
	assert.NotContains(t, m.HTML, "<script>", "el nombre se escapa, no se ejecuta")
	assert.Contains(t, m.HTML, "&lt;script&gt;")
	assert.Contains(t, m.HTML, `href="https://panel.test/verify-email?token=abc"`)
	assert.Contains(t, m.HTML, "#0B1F3A")
	assert.Contains(t, m.Text, "https://panel.test/verify-email?token=abc")
	assert.Contains(t, m.Text, "Contraseña: Clave@1<b>")

	// Un enlace javascript: nunca queda como href ejecutable.
	m, err = b.Render(Recipient{}, "x", Content{Action: &Action{Text: "x", URL: "javascript:alert(1)"}})
	require.NoError(t, err)
	assert.NotContains(t, m.HTML, `href="javascript:`)
}

func TestValidColor(t *testing.T) {
	assert.True(t, ValidColor("#0B1F3A"))
	for _, bad := range []string{"0B1F3A", "#0B1F3", "red", "#0B1F3A;background:url(x)"} {
		assert.False(t, ValidColor(bad), bad)
	}
}

type fakeSender struct {
	calls atomic.Int32
	err   error
	delay time.Duration
}

func (f *fakeSender) Send(ctx context.Context, m Message) error {
	time.Sleep(f.delay)
	f.calls.Add(1)
	return f.err
}

func TestDispatcher(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	f := &fakeSender{delay: 50 * time.Millisecond}
	d := NewDispatcher(f, log)
	d.Go(Message{})
	d.Go(Message{})
	d.Wait(context.Background())
	assert.Equal(t, int32(2), f.calls.Load(), "Wait espera los envíos en curso")

	failing := NewDispatcher(&fakeSender{err: errors.New("smtp caído")}, log)
	assert.Error(t, failing.Send(context.Background(), Message{}), "Send devuelve el error para revertir la operación")

	slow := NewDispatcher(&fakeSender{delay: time.Second}, log)
	slow.Go(Message{})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	slow.Wait(ctx)
	assert.Less(t, time.Since(start), 500*time.Millisecond, "Wait respeta el plazo del apagado")
}
