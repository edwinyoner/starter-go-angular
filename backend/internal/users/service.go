package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/apperr"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/audit"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/imaging"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/mail"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/pagination"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/password"
	"github.com/edwinyoner/starter-go-angular-classic/backend/internal/platform/storage"
)

// PasswordHasher genera y compara hashes (implementado por platform/password).
type PasswordHasher interface {
	Hash(plain string) (string, error)
	Matches(hash, plain string) bool
}

// FileStore guarda los archivos de las fotos (implementado por platform/storage).
type FileStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Delete(ctx context.Context, key string) error
}

// Mailer son los correos que envía este módulo (implementado por notify).
// Los que devuelven error se esperan; los demás son avisos en segundo plano.
type Mailer interface {
	WelcomeWithCredentials(ctx context.Context, to mail.Recipient, password string, roles []string, link string, ttl time.Duration) error
	NewCredentials(ctx context.Context, to mail.Recipient, password, loginURL string) error
	PasswordChanged(to mail.Recipient, at time.Time)
	EmailChanged(oldAddress mail.Recipient)
	AccountActivated(to mail.Recipient, loginURL string)
	AccountDeactivated(to mail.Recipient)
	RolesChanged(to mail.Recipient, roles []string)
}

// Verifier emite enlaces de verificación (implementado por el módulo account).
type Verifier interface {
	IssueVerificationLink(ctx context.Context, userID int64, actorID *int64) (string, error)
	SendVerification(ctx context.Context, userID int64, actorID *int64) error
	VerificationTTL() time.Duration
	LoginURL() string
}

// Sessions cierra las sesiones de un usuario (implementado por el módulo auth).
// Interfaz en lugar de importar auth: users no depende de cómo se manejan los tokens.
type Sessions interface {
	RevokeAllSessions(ctx context.Context, userID int64) error
}

type Service struct {
	repo     Repository
	hasher   PasswordHasher
	sessions Sessions
	files    FileStore
	mailer   Mailer
	verifier Verifier
	log      *slog.Logger
	now      func() time.Time
}

// Deps agrupa las dependencias: con siete, un constructor posicional sería
// fácil de llamar con dos argumentos del mismo tipo intercambiados.
type Deps struct {
	Repo     Repository
	Hasher   PasswordHasher
	Sessions Sessions
	Files    FileStore
	Mailer   Mailer
	Verifier Verifier
	Log      *slog.Logger
}

func NewService(d Deps) *Service {
	return &Service{repo: d.Repo, hasher: d.Hasher, sessions: d.Sessions, files: d.Files,
		mailer: d.Mailer, verifier: d.Verifier, log: d.Log, now: time.Now}
}

func recipient(u User) mail.Recipient {
	return mail.Recipient{UserID: u.ID, Email: u.Email, Name: u.FirstName}
}

func roleNames(roles []RoleRef) []string {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = r.Name
	}
	return names
}

// CreateInput son los datos del formulario de alta.
type CreateInput struct {
	FirstName   string
	LastName    string
	Email       string
	Password    string
	PhoneNumber *string
	Roles       []string // nombres de rol, como en auth-service
}

// UpdateInput: cada campo nil significa "no cambiar".
type UpdateInput struct {
	FirstName   *string
	LastName    *string
	Email       *string
	PhoneNumber *string
	Status      *bool
	Roles       *[]string
}

// ProfileInput es lo que cada usuario puede cambiar de sí mismo en "Mi perfil".
// La foto se cambia aparte, subiendo un archivo (SetPicture).
type ProfileInput struct {
	FirstName   string
	LastName    string
	PhoneNumber *string
	// Email: opcional. Nil = no se cambia. Desde su perfil cualquier usuario
	// cambia su propio correo, con cualquier rol activo (decisión del proyecto).
	Email *string
}

func (s *Service) List(ctx context.Context, f Filter, p pagination.Params) ([]User, int64, error) {
	return s.repo.List(ctx, f, p)
}

// Get devuelve un usuario vigente (los de la papelera dan 404).
func (s *Service) Get(ctx context.Context, id int64) (User, error) {
	u, err := s.repo.Get(ctx, id)
	if err != nil {
		return User{}, err
	}
	if u.IsDeleted() {
		return User{}, errUserNotFound
	}
	return u, nil
}

// Create da de alta un usuario. Nace inactivo y sin verificar, como en
// auth-service. No se envía correo aquí: el administrador decide cuándo
// mandar las credenciales (ResendCredentials), y ese correo trae el enlace
// de verificación que activa la cuenta.
func (s *Service) Create(ctx context.Context, actor Actor, in CreateInput) (User, error) {
	u, err := buildNewUser(in)
	if err != nil {
		return User{}, err
	}
	if len(in.Roles) == 0 {
		return User{}, apperr.InvalidField("roles", "Debe asignar al menos un rol")
	}
	// bcrypt se calcula FUERA de la transacción: tarda ~250 ms y no conviene
	// mantener filas bloqueadas mientras tanto.
	if u.PasswordHash, err = s.hasher.Hash(in.Password); err != nil {
		return User{}, err
	}

	var id int64
	err = s.repo.WithTx(ctx, func(tx Repository) error {
		if err := ensureEmailAvailable(ctx, tx, u.Email, 0); err != nil {
			return err
		}
		roles, err := resolveRoles(ctx, tx, in.Roles)
		if err != nil {
			return err
		}
		if err := EnsureNewRolesAreActive(roles, nil); err != nil {
			return err
		}
		if err := EnsureRolesCanBeGrantedBy(actor, roles); err != nil {
			return err
		}
		if id, err = tx.Create(ctx, u, actor.UserID); err != nil {
			return err
		}
		u.Roles = roles
		if err := tx.ReplaceRoles(ctx, id, u.RoleIDs()); err != nil {
			return err
		}
		return record(ctx, tx, "user.create", id, userChanges(User{}, u, true))
	})
	if err != nil {
		return User{}, err
	}
	s.log.InfoContext(ctx, "usuario creado", "user_id", id, "actor_id", actor.UserID)
	return s.repo.Get(ctx, id)
}

func buildNewUser(in CreateInput) (User, error) {
	first, err := NormalizeName("firstName", in.FirstName)
	if err != nil {
		return User{}, err
	}
	last, err := NormalizeName("lastName", in.LastName)
	if err != nil {
		return User{}, err
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return User{}, err
	}
	phone, err := NormalizePhone(in.PhoneNumber)
	if err != nil {
		return User{}, err
	}
	if !password.MeetsPolicy(in.Password) {
		return User{}, apperr.InvalidField("password", "%s", password.PolicyMessage)
	}
	return User{FirstName: first, LastName: last, Email: email, PhoneNumber: phone}, nil
}

// Update aplica los cambios de un administrador (o del propio usuario sobre
// sus datos básicos). Cada cambio sensible pasa por su regla de dominio.
func (s *Service) Update(ctx context.Context, actor Actor, id int64, in UpdateInput) (User, error) {
	var (
		mailboxChanged, statusChanged, rolesChanged bool
		before, after                               User
	)
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		u, err := tx.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if u.IsDeleted() {
			return errUserNotFound
		}
		if err := u.EnsureCanBeEditedBy(actor); err != nil {
			return err
		}
		before = u

		if in.FirstName != nil {
			if u.FirstName, err = NormalizeName("firstName", *in.FirstName); err != nil {
				return err
			}
		}
		if in.LastName != nil {
			if u.LastName, err = NormalizeName("lastName", *in.LastName); err != nil {
				return err
			}
		}
		if in.PhoneNumber != nil {
			if u.PhoneNumber, err = NormalizePhone(in.PhoneNumber); err != nil {
				return err
			}
		}
		if in.Status != nil && *in.Status != u.Active {
			if err := u.EnsureStatusCanBeChangedBy(actor); err != nil {
				return err
			}
			u.Active = *in.Status
			statusChanged = true
		}

		if in.Email != nil {
			email, err := NormalizeEmail(*in.Email)
			if err != nil {
				return err
			}
			if !equalFold(email, u.Email) {
				if err := u.EnsureEmailCanBeChangedBy(actor); err != nil {
					return err
				}
				if err := ensureEmailAvailable(ctx, tx, email, u.ID); err != nil {
					return err
				}
			}
			mailboxChanged = u.ChangeEmail(email, s.now())
		}

		if in.Roles != nil {
			if len(*in.Roles) == 0 {
				return apperr.InvalidField("roles", "Debe asignar al menos un rol")
			}
			roles, err := resolveRoles(ctx, tx, *in.Roles)
			if err != nil {
				return err
			}
			if err := EnsureNewRolesAreActive(roles, u.Roles); err != nil {
				return err
			}
			if !sameRoles(roles, u.Roles) {
				if err := u.EnsureRolesCanBeChangedBy(actor, roles); err != nil {
					return err
				}
				if err := tx.ReplaceRoles(ctx, u.ID, roleIDs(roles)); err != nil {
					return err
				}
				u.Roles = roles
				rolesChanged = true
			}
		}

		after = u
		if err := tx.Update(ctx, u, actor.UserID); err != nil {
			return err
		}
		return recordChanges(ctx, tx, "user.update", u.ID, userChanges(before, after, false))
	})
	if err != nil {
		return User{}, err
	}
	s.afterUpdate(ctx, actor, before, after, mailboxChanged, statusChanged, rolesChanged)
	return s.repo.Get(ctx, id)
}

// afterUpdate hace lo que sigue a un cambio ya guardado: cerrar sesiones y
// avisar por correo. Nada de esto revierte el cambio si falla.
func (s *Service) afterUpdate(ctx context.Context, actor Actor, before, after User, mailboxChanged, statusChanged, rolesChanged bool) {
	deactivated := statusChanged && !after.Active
	// Un correo nuevo o una cuenta desactivada cierran sus sesiones.
	if mailboxChanged || deactivated {
		s.revokeSessions(ctx, after.ID)
	}
	if mailboxChanged {
		// El correo nuevo queda sin verificar: se le envía su enlace, y a la
		// dirección anterior un aviso (por si el cambio no lo hizo su dueño).
		if err := s.verifier.SendVerification(ctx, after.ID, &actor.UserID); err != nil {
			s.log.ErrorContext(ctx, "no se pudo enviar la verificación del correo nuevo", "user_id", after.ID, "error", err)
		}
		s.mailer.EmailChanged(recipient(before))
	}
	switch {
	case deactivated:
		s.mailer.AccountDeactivated(recipient(after))
	case statusChanged && after.EmailVerified:
		// Sin verificar no podría entrar igual: el aviso llegará al verificar.
		s.mailer.AccountActivated(recipient(after), s.verifier.LoginURL())
	}
	if rolesChanged && !deactivated {
		s.mailer.RolesChanged(recipient(after), roleNames(after.Roles))
	}
}

func (s *Service) Delete(ctx context.Context, actor Actor, id int64) error {
	var deleted User
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		u, err := tx.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if u.IsDeleted() {
			return errUserNotFound
		}
		if err := u.EnsureCanBeDeletedBy(actor); err != nil {
			return err
		}
		deleted = u
		if err := tx.SoftDelete(ctx, id, actor.UserID); err != nil {
			return err
		}
		return record(ctx, tx, "user.delete", id, nil)
	})
	if err != nil {
		return err
	}
	s.revokeSessions(ctx, id)
	s.mailer.AccountDeactivated(recipient(deleted))
	s.log.InfoContext(ctx, "usuario eliminado", "user_id", id, "actor_id", actor.UserID)
	return nil
}

func (s *Service) Restore(ctx context.Context, actor Actor, id int64) (User, error) {
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		u, err := tx.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if err := u.EnsureCanBeRestoredBy(actor); err != nil {
			return err
		}
		if err := tx.Restore(ctx, id, actor.UserID); err != nil {
			return err
		}
		return record(ctx, tx, "user.restore", id, nil)
	})
	if err != nil {
		return User{}, err
	}
	// Sesiones anteriores a la eliminación no deben revivir al restaurar.
	s.revokeSessions(ctx, id)
	u, err := s.repo.Get(ctx, id)
	if err != nil {
		return User{}, err
	}
	if u.EmailVerified {
		s.mailer.AccountActivated(recipient(u), s.verifier.LoginURL())
	}
	return u, nil
}

// ResendCredentials asigna una contraseña nueva elegida por el administrador
// y se la envía por correo, como en auth-service:
//   - Cuenta sin verificar: correo de bienvenida con la contraseña y un
//     enlace de verificación NUEVO (el anterior pudo vencer).
//   - Cuenta verificada: correo con la contraseña nueva.
//
// Si el correo no sale, la contraseña anterior se conserva: la transacción se
// revierte. Sin esto, el usuario quedaría con una contraseña que nadie conoce.
func (s *Service) ResendCredentials(ctx context.Context, actor Actor, id int64, plain string) error {
	if !password.MeetsPolicy(plain) {
		return apperr.InvalidField("password", "%s", password.PolicyMessage)
	}
	u, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := u.EnsureCredentialsCanBeResetBy(actor); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(plain)
	if err != nil {
		return err
	}
	// El enlace se emite ANTES de la transacción: insertarlo necesita leer la
	// fila del usuario (clave foránea), y esa fila la tendremos bloqueada.
	var link string
	if !u.EmailVerified {
		if link, err = s.verifier.IssueVerificationLink(ctx, id, &actor.UserID); err != nil {
			return err
		}
	}

	err = s.repo.WithTx(ctx, func(tx Repository) error {
		u, err := tx.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if u.IsDeleted() {
			return errUserNotFound
		}
		if err := u.EnsureCredentialsCanBeResetBy(actor); err != nil {
			return err
		}
		if err := tx.UpdatePassword(ctx, id, hash, actor.UserID); err != nil {
			return err
		}
		// Sin la contraseña: solo que se generó y se envió una nueva.
		if err := record(ctx, tx, "user.credentials_send", id, nil); err != nil {
			return err
		}
		if link != "" {
			err = s.mailer.WelcomeWithCredentials(ctx, recipient(u), plain, roleNames(u.Roles), link, s.verifier.VerificationTTL())
		} else {
			err = s.mailer.NewCredentials(ctx, recipient(u), plain, s.verifier.LoginURL())
		}
		if err != nil {
			return apperr.Conflict("No se pudo enviar el correo. La contraseña anterior no se modificó.").WithCode("EMAIL_SEND_FAILED")
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.revokeSessions(ctx, id)
	s.log.InfoContext(ctx, "credenciales reenviadas", "user_id", id, "actor_id", actor.UserID)
	return nil
}

// UpdateProfile: el propio usuario cambia solo sus datos personales; correo,
// estado y roles quedan fuera de su alcance.
func (s *Service) UpdateProfile(ctx context.Context, actor Actor, in ProfileInput) (User, error) {
	var (
		mailboxChanged bool
		before, after  User
	)
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		u, err := tx.GetForUpdate(ctx, actor.UserID)
		if err != nil {
			return err
		}
		before = u
		if u.FirstName, err = NormalizeName("firstName", in.FirstName); err != nil {
			return err
		}
		if u.LastName, err = NormalizeName("lastName", in.LastName); err != nil {
			return err
		}
		if u.PhoneNumber, err = NormalizePhone(in.PhoneNumber); err != nil {
			return err
		}
		if in.Email != nil {
			email, err := NormalizeEmail(*in.Email)
			if err != nil {
				return err
			}
			// Sin EnsureEmailCanBeChangedBy: es la propia cuenta y el cambio
			// obliga a verificar el correo nuevo, así que no da acceso a nadie más.
			if !equalFold(email, u.Email) {
				if err := ensureEmailAvailable(ctx, tx, email, u.ID); err != nil {
					return err
				}
			}
			mailboxChanged = u.ChangeEmail(email, s.now())
		}
		after = u
		if err := tx.Update(ctx, u, actor.UserID); err != nil {
			return err
		}
		return recordChanges(ctx, tx, "user.profile_update", u.ID, userChanges(before, after, false))
	})
	if err != nil {
		return User{}, err
	}
	// Igual que al editar un usuario: correo nuevo = sin verificar, sesiones
	// cerradas, enlace al nuevo y aviso al anterior.
	s.afterUpdate(ctx, actor, before, after, mailboxChanged, false, false)
	return s.repo.Get(ctx, actor.UserID)
}

// SetPicture sube o reemplaza la foto de perfil de QUIEN HACE LA PETICIÓN.
//
// Regla (decisión del proyecto): la foto de perfil solo la sube, cambia o quita su
// dueño. Por eso no se recibe un id de destino: el destino es siempre el
// actor, y ninguna ruta puede cambiar la foto de otro usuario.
//
// Orden pensado para no dejar basura ni fotos rotas:
//  1. Se procesa la imagen (valida y re-codifica) antes de tocar nada.
//  2. Se guarda el archivo nuevo con un nombre aleatorio (nunca pisa el actual).
//  3. Se actualiza la base. Si falla, se borra el archivo nuevo.
//  4. Solo entonces se borra la foto anterior.
func (s *Service) SetPicture(ctx context.Context, actor Actor, upload []byte) (User, error) {
	targetID := actor.UserID
	avatar, err := imaging.ProcessAvatar(upload)
	if err != nil {
		return User{}, err
	}
	suffix, err := randomHex(8)
	if err != nil {
		return User{}, err
	}
	key := fmt.Sprintf("avatars/%d-%s%s", targetID, suffix, avatar.Ext)
	if err := s.files.Put(ctx, key, avatar.Data); err != nil {
		return User{}, fmt.Errorf("guardando foto: %w", err)
	}

	old, err := s.replacePicture(ctx, actor, targetID, &key)
	if err != nil {
		s.deleteFile(ctx, key)
		return User{}, err
	}
	s.deleteFile(ctx, old)
	return s.repo.Get(ctx, targetID)
}

// RemovePicture quita la foto de perfil de quien hace la petición (misma regla).
func (s *Service) RemovePicture(ctx context.Context, actor Actor) (User, error) {
	targetID := actor.UserID
	old, err := s.replacePicture(ctx, actor, targetID, nil)
	if err != nil {
		return User{}, err
	}
	s.deleteFile(ctx, old)
	return s.repo.Get(ctx, targetID)
}

// replacePicture cambia la clave en la base aplicando las mismas reglas que
// editar al usuario, y devuelve la clave anterior para borrarla después.
func (s *Service) replacePicture(ctx context.Context, actor Actor, targetID int64, key *string) (string, error) {
	var old string
	err := s.repo.WithTx(ctx, func(tx Repository) error {
		u, err := tx.GetForUpdate(ctx, targetID)
		if err != nil {
			return err
		}
		if u.IsDeleted() {
			return errUserNotFound
		}
		if err := u.EnsureCanBeEditedBy(actor); err != nil {
			return err
		}
		if u.ProfilePicture != nil {
			old = *u.ProfilePicture
		}
		if err := tx.UpdatePicture(ctx, targetID, key, actor.UserID); err != nil {
			return err
		}
		action := "user.picture_update"
		if key == nil {
			action = "user.picture_remove"
		}
		return record(ctx, tx, action, targetID, nil)
	})
	return old, err
}

// deleteFile borra un archivo propio; un fallo solo se registra, porque la
// operación principal ya se completó (queda un archivo huérfano, no un error).
func (s *Service) deleteFile(ctx context.Context, key string) {
	if !storage.IsKey(key) {
		return
	}
	if err := s.files.Delete(ctx, key); err != nil {
		s.log.WarnContext(ctx, "no se pudo borrar la foto anterior", "key", key, "error", err)
	}
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ChangePassword: el usuario cambia su propia contraseña conociendo la actual.
// Al terminar, todas sus sesiones (incluida la actual) se cierran con
// PASSWORD_CHANGED, como en auth-service.
func (s *Service) ChangePassword(ctx context.Context, actor Actor, current, next, confirm string) error {
	if next != confirm {
		return apperr.InvalidField("confirmPassword", "Las contraseñas no coinciden")
	}
	if !password.MeetsPolicy(next) {
		return apperr.InvalidField("newPassword", "%s", password.PolicyMessage)
	}
	u, err := s.repo.Get(ctx, actor.UserID)
	if err != nil {
		return err
	}
	if !s.hasher.Matches(u.PasswordHash, current) {
		return apperr.InvalidField("currentPassword", "La contraseña actual es incorrecta")
	}
	if s.hasher.Matches(u.PasswordHash, next) {
		return apperr.InvalidField("newPassword", "La nueva contraseña debe ser diferente a la actual")
	}
	hash, err := s.hasher.Hash(next)
	if err != nil {
		return err
	}
	err = s.repo.WithTx(ctx, func(tx Repository) error {
		if err := tx.UpdatePassword(ctx, u.ID, hash, actor.UserID); err != nil {
			return err
		}
		return record(ctx, tx, "user.password_change", u.ID, nil)
	})
	if err != nil {
		return err
	}
	s.revokeSessions(ctx, u.ID)
	s.log.InfoContext(ctx, "contraseña cambiada", "user_id", u.ID)
	s.mailer.PasswordChanged(recipient(u), s.now())
	return nil
}

// revokeSessions no hace fallar la operación: el cambio ya se guardó y las
// sesiones viejas igual serán rechazadas por las reglas de SessionEndReason.
func (s *Service) revokeSessions(ctx context.Context, userID int64) {
	if err := s.sessions.RevokeAllSessions(ctx, userID); err != nil {
		s.log.ErrorContext(ctx, "no se pudieron revocar las sesiones", "user_id", userID, "error", err)
	}
}

// --- apoyo ---

func ensureEmailAvailable(ctx context.Context, tx Repository, email string, selfID int64) error {
	id, deleted, err := tx.FindByEmail(ctx, email)
	switch {
	case errors.Is(err, errUserNotFound):
		return nil
	case err != nil:
		return err
	case id == selfID:
		return nil
	case deleted:
		return apperr.Conflict("El correo %s pertenece a un usuario eliminado. Restáuralo desde Eliminados o usa otro correo", email).WithCode("EMAIL_IN_TRASH")
	default:
		return apperr.Conflict("El correo %s ya está registrado en el sistema", email).WithCode("EMAIL_TAKEN")
	}
}

// resolveRoles convierte nombres en roles vigentes; si falta alguno, es un error del formulario.
func resolveRoles(ctx context.Context, tx Repository, names []string) ([]RoleRef, error) {
	unique := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		key := lowerTrim(n)
		if key != "" && !seen[key] {
			seen[key] = true
			unique = append(unique, n)
		}
	}
	roles, err := tx.RolesByNames(ctx, unique)
	if err != nil {
		return nil, err
	}
	if len(roles) != len(unique) {
		return nil, apperr.InvalidField("roles", "Uno o más roles no existen")
	}
	return roles, nil
}

func roleIDs(roles []RoleRef) []int64 {
	ids := make([]int64, len(roles))
	for i, r := range roles {
		ids[i] = r.ID
	}
	return ids
}

func sameRoles(a, b []RoleRef) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[int64]bool, len(b))
	for _, r := range b {
		set[r.ID] = true
	}
	for _, r := range a {
		if !set[r.ID] {
			return false
		}
	}
	return true
}

// --- auditoría ---

// record registra una acción sobre un usuario (en la transacción tx).
func record(ctx context.Context, tx Repository, action string, id int64, changes audit.Changes) error {
	return tx.Audit(ctx, audit.Entry{Action: action, Entity: "users", EntityID: &id, Changes: changes})
}

// recordChanges solo registra si algo cambió de verdad: guardar el formulario
// sin tocar nada no deja rastro.
func recordChanges(ctx context.Context, tx Repository, action string, id int64, changes audit.Changes) error {
	if len(changes) == 0 {
		return nil
	}
	return record(ctx, tx, action, id, changes)
}

// userChanges compara los campos que se auditan. Nunca la contraseña ni su
// hash; la foto se registra como acción aparte. En un alta (created) el
// "antes" va vacío (null) en lugar de los valores en cero.
func userChanges(before, after User, created bool) audit.Changes {
	c := audit.Changes{}
	was := func(v any) any {
		if created {
			return nil
		}
		return v
	}
	c.Set("first_name", was(before.FirstName), after.FirstName)
	c.Set("last_name", was(before.LastName), after.LastName)
	c.Set("email", was(before.Email), after.Email)
	c.Set("phone_number", was(before.PhoneNumber), after.PhoneNumber)
	c.Set("status", was(before.Active), after.Active)
	if !created {
		c.Set("email_verified", before.EmailVerified, after.EmailVerified)
	}
	c.Set("roles", was(roleNames(before.Roles)), roleNames(after.Roles))
	return c
}
