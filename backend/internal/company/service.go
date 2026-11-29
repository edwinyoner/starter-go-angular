package company

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/edwinyoner/starter-go-angular/backend/internal/platform/audit"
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
	var updated Company
	err = s.repo.WithTx(ctx, func(tx Repository) error {
		before, err := tx.GetForUpdate(ctx)
		if err != nil {
			return err
		}
		if updated, err = tx.Update(ctx, c, actorID); err != nil {
			return err
		}
		changes := companyChanges(before, updated)
		if len(changes) == 0 {
			return nil // guardar sin cambios no deja rastro
		}
		return record(ctx, tx, "company.update", changes)
	})
	if err == nil {
		s.forgetBrand()
	}
	return updated, err
}

// record registra una acción sobre la empresa (fila única, id 1).
func record(ctx context.Context, tx Repository, action string, changes audit.Changes) error {
	id := int64(1)
	return tx.Audit(ctx, audit.Entry{Action: action, Entity: "company", EntityID: &id, Changes: changes})
}

// companyChanges compara los campos editables (el logo se registra aparte).
func companyChanges(b, a Company) audit.Changes {
	return audit.Changes{}.
		Set("legal_name", b.LegalName, a.LegalName).
		Set("trade_name", b.TradeName, a.TradeName).
		Set("system_name", b.SystemName, a.SystemName).
		Set("tax_id", b.TaxID, a.TaxID).
		Set("tagline", b.Tagline, a.Tagline).
		Set("country", b.Country, a.Country).
		Set("department", b.Department, a.Department).
		Set("province", b.Province, a.Province).
		Set("district", b.District, a.District).
		Set("fiscal_address", b.FiscalAddress, a.FiscalAddress).
		Set("email", b.Email, a.Email).
		Set("phone", b.Phone, a.Phone).
		Set("website", b.Website, a.Website).
		Set("timezone", b.Timezone, a.Timezone)
}

// SetLogo sube o reemplaza el logo. Mismo orden que la foto de perfil, para
// no dejar archivos huérfanos ni un logo roto:
//  1. Se valida y re-codifica la imagen (PNG conserva la transparencia).
//  2. Se guarda con nombre aleatorio (nunca pisa el actual, que puede estar en
//     caché), junto con su copia recortada (TrimmedKey) para el login.
//  3. Se actualiza la base; si falla, se borra el archivo nuevo.
//  4. Solo entonces se borra el logo anterior.
func (s *Service) SetLogo(ctx context.Context, actorID int64, upload []byte) (Company, error) {
	// Mismas reglas que la foto (JPG/PNG/WebP, 2 MB).
	img, err := imaging.ProcessLogo(upload)
	if err != nil {
		return Company{}, err
	}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return Company{}, err
	}
	key := fmt.Sprintf("company/logo-%s%s", hex.EncodeToString(suffix), img.Original.Ext)
	if err := s.files.Put(ctx, key, img.Original.Data); err != nil {
		return Company{}, fmt.Errorf("guardando logo: %w", err)
	}
	if err := s.files.Put(ctx, TrimmedKey(key), img.Trimmed.Data); err != nil {
		s.deleteLogo(ctx, &key)
		return Company{}, fmt.Errorf("guardando logo recortado: %w", err)
	}
	old, err := s.replaceLogo(ctx, &key, actorID)
	if err != nil {
		s.deleteLogo(ctx, &key)
		return Company{}, err
	}
	s.deleteLogo(ctx, old)
	s.forgetBrand()
	return s.repo.Get(ctx)
}

// RemoveLogo quita el logo: el panel vuelve a mostrar las iniciales.
func (s *Service) RemoveLogo(ctx context.Context, actorID int64) (Company, error) {
	old, err := s.replaceLogo(ctx, nil, actorID)
	if err != nil {
		return Company{}, err
	}
	s.deleteLogo(ctx, old)
	s.forgetBrand()
	return s.repo.Get(ctx)
}

// replaceLogo cambia la clave del logo y lo registra en la misma transacción.
func (s *Service) replaceLogo(ctx context.Context, key *string, actorID int64) (*string, error) {
	var old *string
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		var err error
		if old, err = tx.ReplaceLogo(ctx, key, actorID); err != nil {
			return err
		}
		if old == nil && key == nil {
			return nil // quitar un logo que no había no es un cambio
		}
		action := "company.logo_update"
		if key == nil {
			action = "company.logo_remove"
		}
		return record(ctx, tx, action, nil)
	})
	return old, err
}

// TrimmedKey es la clave de la copia recortada: la del logo con "-trim"
// antes de la extensión (company/logo-ab12.png -> company/logo-ab12-trim.png).
// Se deriva de la clave guardada, así no hace falta otra columna.
func TrimmedKey(key string) string {
	ext := path.Ext(key)
	return strings.TrimSuffix(key, ext) + "-trim" + ext
}

// LogoTrimmedURL es la dirección del logo recortado (solo para el login).
// Un logo subido antes de existir la copia no la tiene: el panel vuelve al
// original si esta no carga.
func (s *Service) LogoTrimmedURL(c Company) *string {
	if c.Logo == nil || !storage.IsKey(*c.Logo) {
		return nil
	}
	u := s.files.URL(TrimmedKey(*c.Logo))
	return &u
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
// cambiar el nombre del sistema o el logo en el panel, el siguiente correo ya los usa.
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
	b.AppName = c.SystemName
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

// deleteLogo borra el logo y su copia recortada; si falla solo se registra:
// el cambio ya se guardó y un archivo huérfano no afecta a nadie.
func (s *Service) deleteLogo(ctx context.Context, key *string) {
	if key == nil || !storage.IsKey(*key) {
		return
	}
	for _, k := range []string{*key, TrimmedKey(*key)} {
		if err := s.files.Delete(ctx, k); err != nil {
			s.log.Warn("no se pudo borrar el logo anterior", "key", k, "error", err)
		}
	}
}
