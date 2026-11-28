// Reglas del módulo users que el panel anticipa (la API las vuelve a revisar).
import { User } from './users.models';

export const ADMIN_ROLE = 'ADMIN';

/** Motivo que se muestra en el botón Eliminar deshabilitado del propio registro. */
export const SELF_DELETE = 'No puedes eliminar tu propia cuenta';
/**
 * Igual que users.ensureAdminManagedByAdmin en el backend (403 ADMIN_PROTECTED):
 * mensaje corto que dice qué acción no se puede hacer.
 */
export const noPermission = (action: string) => `No tienes permiso suficiente para ${action} este usuario`;

/** ¿Tiene ADMIN entre sus roles (aunque no sea el que usa ahora)? */
export function hasAdminRole(u: Pick<User, 'roles'>): boolean {
  return u.roles.some((r) => r.name === ADMIN_ROLE);
}

/**
 * A una cuenta con rol ADMIN solo la edita, elimina o restaura quien entró
 * con ADMIN. Los datos propios siempre se pueden editar.
 */
export function editBlockedReason(u: User, myId: number | undefined, activeRole: string): string | null {
  if (u.id === myId) return null;
  return hasAdminRole(u) && activeRole !== ADMIN_ROLE ? noPermission('editar') : null;
}

export function deleteBlockedReason(u: User, myId: number | undefined, activeRole: string): string | null {
  if (u.id === myId) return SELF_DELETE;
  return hasAdminRole(u) && activeRole !== ADMIN_ROLE ? noPermission('eliminar') : null;
}

/** Restaurar de la papelera: misma protección de ADMIN. */
export function restoreBlockedReason(u: User, activeRole: string): string | null {
  return hasAdminRole(u) && activeRole !== ADMIN_ROLE ? noPermission('restaurar') : null;
}
