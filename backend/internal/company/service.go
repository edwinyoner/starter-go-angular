package company

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/imaging"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/mail"
	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/storage"
)

// Service contiene los casos de uso de la empresa.
type Service struct {
	repo  Repository
	files storage.Storage
	// fallback es la marca del entorno (APP_NAME, BRAND_COLOR, BRAND_LOGO_URL):
	// se usa en los correos si la base no responde, y su color siempre.
	fallback mail.Brand
	log      *slog.Logger

	// Caché corto de la marca: un correo arma asunto y cuerpo y pediría la
	// marca varias veces. Se descarta al editar la empresa en esta instancia;
	// con varias instancias, las demás la ven en máximo brandTTL.
	mu       sync.Mutex
	brand    mail.Brand
	brandExp time.Time
}

const brandTTL = 30 * time.Second

func NewService(repo Repository, files storage.Storage, fallback mail.Brand, log *slog.Logger) *Service {
	return &Service{repo: repo, files: files, fallback: fallback, log: log}
}

func (s *Service) Get(ctx context.Context) (Company, error) { return s.repo.Get(ctx) }

// Update reemplaza los datos editables tras validarlos.
func (s *Service) Update(ctx context.Context, actorID int64, in Input) (Company, error) {
	c, err := in.Normalize()
	if err != nil {
		return Company{}, err
	}
	updated, err := s.repo.Update(ctx, c, actorID)
	if err == nil {
		s.forgetBrand()
	}
	return updated, err
}

// SetLogo sube o reemplaza el logo. Mismo orden que la foto de perfil, para
// no dejar archivos huérfanos ni un logo roto:
//  1. Se valida y re-codifica la imagen (PNG conserva la transparencia).
//  2. Se guarda con nombre aleatorio (nunca pisa el actual, que puede estar en caché).
//  3. Se actualiza la base; si falla, se borra el archivo nuevo.
//  4. Solo entonces se borra el logo anterior.
func (s *Service) SetLogo(ctx context.Context, actorID int64, upload []byte) (Company, error) {
	// Mismas reglas que la foto (JPG/PNG/WebP, 2 MB), pero se recorta el
	// margen vacío para que el logo ocupe todo su espacio en el panel.
	img, err := imaging.ProcessLogo(upload)
	if err != nil {
		return Company{}, err
	}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return Company{}, err
	}
	key := fmt.Sprintf("company/logo-%s%s", hex.EncodeToString(suffix), img.Ext)
	if err := s.files.Put(ctx, key, img.Data); err != nil {
		return Company{}, fmt.Errorf("guardando logo: %w", err)
	}
	old, err := s.repo.ReplaceLogo(ctx, &key, actorID)
	if err != nil {
		s.deleteFile(ctx, &key)
		return Company{}, err
	}
	s.deleteFile(ctx, old)
	s.forgetBrand()
	return s.repo.Get(ctx)
}

// RemoveLogo quita el logo: el panel vuelve a mostrar las iniciales.
func (s *Service) RemoveLogo(ctx context.Context, actorID int64) (Company, error) {
	old, err := s.repo.ReplaceLogo(ctx, nil, actorID)
	if err != nil {
		return Company{}, err
	}
	s.deleteFile(ctx, old)
	s.forgetBrand()
	return s.repo.Get(ctx)
}

// LogoURL convierte la clave guardada en la dirección pública.
func (s *Service) LogoURL(c Company) *string {
	if c.Logo == nil || !storage.IsKey(*c.Logo) {
		return nil
	}
	u := s.files.URL(*c.Logo)
	return &u
}

// Brand arma la marca de los correos con los datos ACTUALES de la empresa: al
// cambiar el nombre o el logo en el panel, el siguiente correo ya los usa.
// Implementa notify.BrandSource. Si la base falla, el correo sale igual con
// la marca del entorno: un aviso no debe perderse por eso.
func (s *Service) Brand(ctx context.Context) mail.Brand {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.brandExp) {
		return s.brand
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c, err := s.repo.Get(ctx)
	if err != nil {
		s.log.Warn("no se pudo leer la empresa para el correo; se usa la marca del entorno", "error", err)
		return s.fallback
	}
	b := s.fallback
	b.AppName = c.TradeName
	if u := s.LogoURL(c); u != nil {
		b.LogoURL = *u
	}
	s.brand, s.brandExp = b, time.Now().Add(brandTTL)
	return b
}

func (s *Service) forgetBrand() {
	s.mu.Lock()
	s.brandExp = time.Time{}
	s.mu.Unlock()
}

// deleteFile borra un archivo propio; si falla solo se registra: el cambio ya
// se guardó y un archivo huérfano no afecta a nadie.
func (s *Service) deleteFile(ctx context.Context, key *string) {
	if key == nil || !storage.IsKey(*key) {
		return
	}
	if err := s.files.Delete(ctx, *key); err != nil {
		s.log.Warn("no se pudo borrar el logo anterior", "key", *key, "error", err)
	}
}
