package roles

import (
	"context"
	"errors"
	"slices"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/permissions"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/authz"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// View es un rol listo para mostrar: con sus permisos y cuántos usuarios lo tienen.
type View struct {
	Role        Role
	Permissions []permissions.Permission
	UserCount   int64
}

// CreateInput son los datos del formulario de creación.
type CreateInput struct {
	Name          string
	Description   *string
	Status        *bool // nil = activo
	PermissionIDs []int64
}

// UpdateInput: cada campo nil significa "no cambiar".
type UpdateInput struct {
	Name          *string
	Description   *string
	Status        *bool
	PermissionIDs *[]int64
}

func (s *Service) List(ctx context.Context, f Filter, p pagination.Params) ([]View, int64, error) {
	items, total, err := s.repo.List(ctx, f, p)
	if err != nil {
		return nil, 0, err
	}
	views, err := s.views(ctx, items)
	return views, total, err
}

func (s *Service) ListActive(ctx context.Context) ([]View, error) {
	items, err := s.repo.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	return s.views(ctx, items)
}

func (s *Service) Get(ctx context.Context, id int64) (View, error) {
	role, err := s.repo.Get(ctx, id)
	if err != nil {
		return View{}, err
	}
	if role.IsDeleted() {
		// Un rol en la papelera no se ve por su id normal (como auth-service).
		return View{}, errRoleNotFound
	}
	return s.view(ctx, s.repo, role)
}

func (s *Service) Create(ctx context.Context, actor authz.Principal, in CreateInput) (View, error) {
	name, err := NormalizeName(in.Name)
	if err != nil {
		return View{}, err
	}
	description, err := NormalizeDescription(in.Description)
	if err != nil {
		return View{}, err
	}
	if len(in.PermissionIDs) == 0 {
		return View{}, apperr.InvalidField("permissionIds", "El rol debe tener al menos un permiso")
	}

	var created Role
	err = s.repo.WithTx(ctx, func(tx Repository) error {
		if err := ensureNameAvailable(ctx, tx, name, 0); err != nil {
			return err
		}
		role := Role{Name: name, Description: description, Active: true}
		if err := s.applyPermissions(ctx, tx, &role, in.PermissionIDs, actor); err != nil {
			return err
		}
		if in.Status != nil {
			if err := role.ChangeStatus(*in.Status, 0); err != nil {
				return err
			}
		}
		id, err := tx.Create(ctx, role, actor.UserID)
		if err != nil {
			return err
		}
		if err := tx.ReplacePermissions(ctx, id, role.PermissionIDs); err != nil {
			return err
		}
		if created, err = tx.Get(ctx, id); err != nil {
			return err
		}
		return recordRole(ctx, tx, "role.create", nil, created)
	})
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, s.repo, created)
}

func (s *Service) Update(ctx context.Context, actor authz.Principal, id int64, in UpdateInput) (View, error) {
	var updated Role
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		role, err := tx.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if role.IsDeleted() {
			return errRoleNotFound
		}
		original := role

		// Nombre y descripción: lo que no llega se conserva.
		name, description := role.Name, role.Description
		if in.Name != nil {
			if name, err = NormalizeName(*in.Name); err != nil {
				return err
			}
		}
		if in.Description != nil {
			if description, err = NormalizeDescription(in.Description); err != nil {
				return err
			}
		}
		if name != role.Name && !role.IsSystem {
			if err := ensureNameAvailable(ctx, tx, name, role.ID); err != nil {
				return err
			}
		}
		if err := role.UpdateDetails(name, description); err != nil {
			return err
		}

		if in.Status != nil {
			count, err := tx.CountUsers(ctx, role.ID)
			if err != nil {
				return err
			}
			if err := role.ChangeStatus(*in.Status, count); err != nil {
				return err
			}
		}

		permsChanged := false
		if in.PermissionIDs != nil {
			if err := s.applyPermissions(ctx, tx, &role, *in.PermissionIDs, actor); err != nil {
				return err
			}
			permsChanged = !sameIDs(role.PermissionIDs, original.PermissionIDs)
		}

		if role.Name != original.Name || !equalPtr(role.Description, original.Description) || role.Active != original.Active || permsChanged {
			if err := tx.Update(ctx, role, actor.UserID); err != nil {
				return err
			}
		}
		if permsChanged {
			if err := tx.ReplacePermissions(ctx, role.ID, role.PermissionIDs); err != nil {
				return err
			}
		}
		if updated, err = tx.Get(ctx, role.ID); err != nil {
			return err
		}
		return recordRole(ctx, tx, "role.update", &original, updated)
	})
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, s.repo, updated)
}

func (s *Service) Delete(ctx context.Context, actor authz.Principal, id int64) error {
	return s.repo.WithTx(ctx, func(tx Repository) error {
		role, err := tx.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if role.IsDeleted() {
			return errRoleNotFound
		}
		count, err := tx.CountUsers(ctx, role.ID)
		if err != nil {
			return err
		}
		if err := role.EnsureCanBeDeleted(count); err != nil {
			return err
		}
		if err := tx.SoftDelete(ctx, role.ID, actor.UserID); err != nil {
			return err
		}
		return recordRole(ctx, tx, "role.delete", &role, role)
	})
}

func (s *Service) Restore(ctx context.Context, actor authz.Principal, id int64) (View, error) {
	var restored Role
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		role, err := tx.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if err := role.EnsureCanBeRestored(); err != nil {
			return err
		}
		if err := tx.Restore(ctx, role.ID, actor.UserID); err != nil {
			return err
		}
		if restored, err = tx.Get(ctx, role.ID); err != nil {
			return err
		}
		return recordRole(ctx, tx, "role.restore", &restored, restored)
	})
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, s.repo, restored)
}

// applyPermissions valida que los ids existan y aplica la regla de dominio
// (incluida la anti-escalada con los permisos de quien hace el cambio).
func (s *Service) applyPermissions(ctx context.Context, tx Repository, role *Role, ids []int64, actor authz.Principal) error {
	// Nombres de los nuevos y de los actuales (para saber qué se quita).
	names, err := tx.PermissionNames(ctx, append(slices.Clone(ids), role.PermissionIDs...))
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, ok := names[id]; !ok {
			return apperr.InvalidField("permissionIds", "Permiso no disponible: %d", id)
		}
	}
	return role.ReplacePermissions(ids, actor.IsActiveAdmin(), func(id int64) bool {
		return slices.Contains(actor.Permissions, names[id])
	}, func(id int64) string { return names[id] })
}

// ensureNameAvailable aplica la unicidad incluyendo la papelera, con un
// mensaje distinto si el nombre pertenece a un rol eliminado.
func ensureNameAvailable(ctx context.Context, tx Repository, name string, selfID int64) error {
	id, deleted, err := tx.FindByName(ctx, name)
	switch {
	case errors.Is(err, errRoleNotFound):
		return nil
	case err != nil:
		return err
	case id == selfID:
		return nil
	case deleted:
		return apperr.Conflict("El nombre %s pertenece a un rol eliminado. Restáuralo desde Eliminados o usa otro nombre", name).WithCode("ROLE_NAME_IN_TRASH")
	default:
		return apperr.Conflict("El nombre %s ya está en uso", name).WithCode("ROLE_NAME_TAKEN")
	}
}

func (s *Service) view(ctx context.Context, repo Repository, role Role) (View, error) {
	views, err := s.viewsWith(ctx, repo, []Role{role})
	if err != nil {
		return View{}, err
	}
	return views[0], nil
}

func (s *Service) views(ctx context.Context, items []Role) ([]View, error) {
	return s.viewsWith(ctx, s.repo, items)
}

func (s *Service) viewsWith(ctx context.Context, repo Repository, items []Role) ([]View, error) {
	ids := make([]int64, len(items))
	for i, r := range items {
		ids[i] = r.ID
	}
	perms, err := repo.PermissionsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	counts, err := repo.UserCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]View, len(items))
	for i, r := range items {
		out[i] = View{Role: r, Permissions: perms[r.ID], UserCount: counts[r.ID]}
	}
	return out, nil
}

// recordRole registra una acción sobre un rol (en la transacción tx). Los
// permisos se guardan por NOMBRE (users.read...) y no por id: así el registro
// se entiende sin cruzar tablas. En un alta (before nil) van todos; en una
// edición, solo los agregados y los quitados. Sin cambios reales no se
// registra nada.
func recordRole(ctx context.Context, tx Repository, action string, before *Role, after Role) error {
	c := audit.Changes{}
	var beforeIDs []int64
	if before == nil {
		c.Set("name", nil, after.Name)
		c.Set("description", nil, after.Description)
		c.Set("status", nil, after.Active)
	} else {
		c.Set("name", before.Name, after.Name)
		c.Set("description", before.Description, after.Description)
		c.Set("status", before.Active, after.Active)
		beforeIDs = before.PermissionIDs
	}
	added, removed := diffIDs(beforeIDs, after.PermissionIDs)
	if len(added)+len(removed) > 0 {
		names, err := tx.PermissionNames(ctx, append(slices.Clone(added), removed...))
		if err != nil {
			return err
		}
		if len(added) > 0 {
			c.Note("permissions_added", sortedNames(names, added))
		}
		if len(removed) > 0 {
			c.Note("permissions_removed", sortedNames(names, removed))
		}
	}
	if action == "role.update" && len(c) == 0 {
		return nil
	}
	return tx.Audit(ctx, audit.Entry{Action: action, Entity: "roles", EntityID: &after.ID, Changes: c})
}

// diffIDs devuelve los ids que están en b y no en a (agregados) y al revés.
func diffIDs(a, b []int64) (added, removed []int64) {
	for _, id := range b {
		if !slices.Contains(a, id) {
			added = append(added, id)
		}
	}
	for _, id := range a {
		if !slices.Contains(b, id) {
			removed = append(removed, id)
		}
	}
	return added, removed
}

func sortedNames(names map[int64]string, ids []int64) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, names[id])
	}
	slices.Sort(out)
	return out
}
