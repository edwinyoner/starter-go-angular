package captcha

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	turnstileURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	recaptchaURL = "https://recaptchaenterprise.googleapis.com/v1/projects/%s/assessments"
)

// --- Cloudflare Turnstile ---

type turnstile struct {
	secret    string
	endpoint  string
	client    *http.Client
	hostnames map[string]bool
	allowTest bool
}

// Verify llama a siteverify. Cada token sirve una sola vez y vence a los 5
// minutos: el proveedor lo marca como inválido si se reutiliza.
func (t *turnstile) Verify(ctx context.Context, token, action, remoteIP string) error {
	form := url.Values{"secret": {t.secret}, "response": {token}, "remoteip": {remoteIP}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		Success    bool     `json:"success"`
		Action     string   `json:"action"`
		Hostname   string   `json:"hostname"`
		ErrorCodes []string `json:"error-codes"`
		Metadata   struct {
			Testing bool `json:"result_with_testing_key"`
		} `json:"metadata"`
	}
	if err := doJSON(t.client, req, &out); err != nil {
		return err
	}
	// Una clave secreta mal puesta no es culpa del usuario: se reporta como
	// "no disponible" para que quede en el log.
	for _, code := range out.ErrorCodes {
		if code == "invalid-input-secret" || code == "missing-input-secret" {
			return fmt.Errorf("%w: CAPTCHA_SECRET_KEY rechazada por Turnstile", ErrUnavailable)
		}
	}
	if !out.Success || (out.Action != "" && out.Action != action) {
		return ErrInvalid
	}
	// Claves de prueba (siempre aprueban, con hostname example.com): válidas
	// solo fuera de producción. En producción se rechazan por si quedaron
	// puestas por error.
	if out.Metadata.Testing {
		if !t.allowTest {
			return fmt.Errorf("%w: CAPTCHA_SECRET_KEY es una clave de prueba", ErrUnavailable)
		}
		return nil
	}
	// El token debe venir del panel y no de otro sitio que use la misma
	// clave pública (alguien podría resolver captchas en su página y
	// reutilizarlos aquí).
	if !t.hostnames[out.Hostname] {
		return ErrInvalid
	}
	return nil
}

// --- reCAPTCHA de Google Cloud (Enterprise) ---

type recaptcha struct {
	apiKey, project, siteKey string
	minScore                 float64
	hostnames                map[string]bool
	endpoint                 string // con %s para el id del proyecto
	client                   *http.Client
}

// Verify crea una "evaluación" (createAssessment): Google confirma que el
// token es válido y de esta acción, y devuelve un puntaje de 0 (bot) a 1
// (persona). Por debajo de RECAPTCHA_MIN_SCORE se rechaza.
func (r *recaptcha) Verify(ctx context.Context, token, action, remoteIP string) error {
	body, _ := json.Marshal(map[string]any{"event": map[string]string{
		"token": token, "siteKey": r.siteKey, "expectedAction": action, "userIpAddress": remoteIP,
	}})
	endpoint := fmt.Sprintf(r.endpoint, url.PathEscape(r.project)) + "?key=" + url.QueryEscape(r.apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		TokenProperties struct {
			Valid    bool   `json:"valid"`
			Action   string `json:"action"`
			Hostname string `json:"hostname"`
		} `json:"tokenProperties"`
		RiskAnalysis struct {
			Score float64 `json:"score"`
		} `json:"riskAnalysis"`
	}
	if err := doJSON(r.client, req, &out); err != nil {
		return err
	}
	if !out.TokenProperties.Valid || out.TokenProperties.Action != action ||
		!r.hostnames[out.TokenProperties.Hostname] || out.RiskAnalysis.Score < r.minScore {
		return ErrInvalid
	}
	return nil
}

// doJSON hace la petición y decodifica la respuesta. Un estado distinto de
// 200 (clave o proyecto mal configurados, cuota agotada) es "no disponible".
func doJSON(client *http.Client, req *http.Request, out any) error {
	res, err := client.Do(req)
	if err != nil {
		// El error de url.Error incluye la URL, y en reCAPTCHA esta lleva la
		// API key: se reporta sin ella.
		return fmt.Errorf("%w: sin respuesta del proveedor", ErrUnavailable)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: el proveedor respondió %d", ErrUnavailable, res.StatusCode)
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(out); err != nil {
		return fmt.Errorf("%w: respuesta ilegible", ErrUnavailable)
	}
	return nil
}
