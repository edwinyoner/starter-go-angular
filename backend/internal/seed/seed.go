// Package seed sincroniza los datos base al arrancar: el catálogo de
// permisos, el rol ADMIN, el usuario ADMIN inicial y la fila de la empresa.
//
// Es idempotente: se ejecuta en cada arranque y solo agrega lo que falta.
// Nunca borra permisos ni sobrescribe cuentas existentes.
package seed

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/company"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/config"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/database/db"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/password"
)

// Hasher es lo único que el seeder necesita de bcrypt.
type Hasher interface {
	Hash(plain string) (string, error)
}

// Run ejecuta todo en una sola transacción: o queda completo o no queda nada.
//
// Devuelve el id del ADMIN inicial si se acaba de crear (0 si ya existía).
// El correo de verificación lo envía quien llama, DESPUÉS de confirmar la
// transacción: enviarlo dentro arriesgaría un enlace a una cuenta que al
// final no se guardó.
func Run(ctx context.Context, pool *pgxpool.Pool, cfg config.SeedConfig, hasher Hasher, log *slog.Logger) (int64, error) {
	var createdAdminID int64
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := db.New(tx)

		// 1. Permisos del catálogo (agrega los nuevos, actualiza descripciones).
		// Se recuerdan los que ADMIN debe recibir: los nuevos (módulo recién
		// agregado) y los centrales, que nunca se le pueden quitar.
		var grant []int64
		for _, p := range permissions.Catalog {
			desc := p.Description
			row, err := q.UpsertPermission(ctx, db.UpsertPermissionParams{Name: p.Name, Description: &desc})
			if err != nil {
				return fmt.Errorf("sembrando permiso %s: %w", p.Name, err)
			}
			if row.Inserted || permissions.IsCore(p.Name) {
				grant = append(grant, row.ID)
			}
		}

		// 2. Rol ADMIN del sistema. Al crearlo recibe todos los permisos; en
		// los arranques siguientes solo los nuevos y los centrales. Así un
		// permiso que el administrador le quitó desde el panel no vuelve solo.
		adminDesc := "Acceso completo al sistema"
		adminRole, err := q.EnsureSystemRole(ctx, db.EnsureSystemRoleParams{Name: authz.AdminRole, Description: &adminDesc})
		if err != nil {
			return fmt.Errorf("sembrando rol ADMIN: %w", err)
		}
		adminRoleID := adminRole.ID
		if adminRole.Inserted {
			if err := q.GrantAllPermissions(ctx, adminRoleID); err != nil {
				return fmt.Errorf("concediendo permisos a ADMIN: %w", err)
			}
		}
		for _, id := range grant {
			if err := q.GrantPermission(ctx, db.GrantPermissionParams{RoleID: adminRoleID, PermissionID: id}); err != nil {
				return fmt.Errorf("concediendo permiso a ADMIN: %w", err)
			}
		}

		// 3. Empresa: se crea una sola vez con los datos del entorno; después
		// solo se edita desde el panel (EnsureCompany no sobrescribe).
		if err := seedCompany(ctx, q, cfg); err != nil {
			return err
		}

		// 4. Usuario ADMIN inicial.
		if createdAdminID, err = seedAdminUser(ctx, q, adminRoleID, cfg, hasher, log); err != nil {
			return err
		}

		log.Info("datos base sincronizados", "permisos", len(permissions.Catalog))
		return nil
	})
	if err != nil {
		return 0, err
	}
	return createdAdminID, nil
}

func seedAdminUser(ctx context.Context, q *db.Queries, adminRoleID int64, cfg config.SeedConfig, hasher Hasher, log *slog.Logger) (int64, error) {
	if cfg.AdminEmail == "" {
		// Sin correo configurado solo se exige que ya exista algún ADMIN activo;
		// si no, nadie podría entrar a administrar el sistema.
		n, err := q.CountActiveAdmins(ctx, adminRoleID)
		if err != nil {
			return 0, fmt.Errorf("contando administradores: %w", err)
		}
		if n == 0 {
			return 0, errors.New("no existe ningún usuario ADMIN activo: define ADMIN_EMAIL y ADMIN_PASSWORD en .env")
		}
		return 0, nil
	}

	_, err := q.FindUserIDByEmail(ctx, cfg.AdminEmail)
	if err == nil {
		// Ya existe (incluso en la papelera): no se toca. La contraseña del
		// entorno solo sirve para el primer arranque.
		log.Debug("el usuario ADMIN inicial ya existe; no se modifica")
		return 0, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("buscando usuario ADMIN: %w", err)
	}

	if _, err := mail.ParseAddress(cfg.AdminEmail); err != nil {
		return 0, errors.New("ADMIN_EMAIL no tiene un formato de correo válido")
	}
	if !password.MeetsPolicy(cfg.AdminPassword) {
		return 0, errors.New("ADMIN_PASSWORD no cumple la política: " + password.PolicyMessage)
	}
	hash, err := hasher.Hash(cfg.AdminPassword)
	if err != nil {
		return 0, err
	}
	userID, err := q.InsertSeedUser(ctx, db.InsertSeedUserParams{
		FirstName:    cfg.AdminFirstName,
		LastName:     cfg.AdminLastName,
		Email:        cfg.AdminEmail,
		PasswordHash: hash,
	})
	if err != nil {
		return 0, fmt.Errorf("creando usuario ADMIN: %w", err)
	}
	if err := q.AssignRole(ctx, db.AssignRoleParams{UserID: userID, RoleID: adminRoleID}); err != nil {
		return 0, fmt.Errorf("asignando rol ADMIN: %w", err)
	}
	// Solo el id: ni la contraseña ni el correo van a los logs.
	log.Info("usuario ADMIN inicial creado; debe verificar su correo", "user_id", userID)
	return userID, nil
}

// seedCompany crea la fila única de la empresa si no existe. Un RUC del
// entorno se valida igual que en el panel: mejor no arrancar que guardar uno
// con un dígito equivocado.
func seedCompany(ctx context.Context, q *db.Queries, cfg config.SeedConfig) error {
	var taxID *string
	if cfg.CompanyTaxID != "" {
		if !company.ValidRUC(cfg.CompanyTaxID) {
			return errors.New("COMPANY_TAX_ID no es un RUC válido (11 dígitos con dígito verificador correcto)")
		}
		taxID = &cfg.CompanyTaxID
	}
	// config.Load ya completa estos nombres con APP_NAME; el respaldo cubre
	// configuraciones armadas a mano (pruebas) para no guardar un nombre vacío.
	trade := cmp.Or(cfg.CompanyTradeName, "Mi empresa")
	err := q.EnsureCompany(ctx, db.EnsureCompanyParams{
		LegalName:  cmp.Or(cfg.CompanyLegalName, trade),
		TradeName:  trade,
		SystemName: cmp.Or(cfg.CompanySystemName, "System"),
		TaxID:      taxID,
	})
	if err != nil {
		return fmt.Errorf("sembrando empresa: %w", err)
	}
	return nil
}
