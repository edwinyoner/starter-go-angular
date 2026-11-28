package mail

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Dispatcher envía en segundo plano los correos que son solo avisos (cuenta
// desactivada, contraseña cambiada...).
//
// Por qué en segundo plano:
//   - El usuario no espera los segundos que tarda un SMTP.
//   - Si el correo falla, la operación ya se guardó y no debe revertirse.
//   - En "olvidé mi contraseña", responder igual de rápido exista o no el
//     correo evita que se pueda adivinar qué cuentas existen midiendo tiempos.
//
// Wait se llama al apagar la API: los correos en curso terminan antes de salir.
type Dispatcher struct {
	sender Sender
	log    *slog.Logger
	wg     sync.WaitGroup
}

func NewDispatcher(sender Sender, log *slog.Logger) *Dispatcher {
	return &Dispatcher{sender: sender, log: log}
}

// Send envía y espera el resultado (para correos de los que depende la operación).
func (d *Dispatcher) Send(ctx context.Context, m Message) error {
	if err := d.sender.Send(ctx, m); err != nil {
		d.log.ErrorContext(ctx, "no se pudo enviar el correo", "tag", m.Tag, "user_id", m.To.UserID, "error", err)
		return err
	}
	d.log.InfoContext(ctx, "correo enviado", "tag", m.Tag, "user_id", m.To.UserID)
	return nil
}

// Go envía sin esperar. Usa un contexto propio: el de la petición se cancela
// apenas se responde al cliente.
func (d *Dispatcher) Go(m Message) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_ = d.Send(ctx, m)
	}()
}

// Wait espera los envíos en curso, como máximo hasta que venza ctx.
func (d *Dispatcher) Wait(ctx context.Context) {
	done := make(chan struct{})
	go func() { d.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		d.log.Warn("se apagó la API con correos aún en envío")
	}
}
