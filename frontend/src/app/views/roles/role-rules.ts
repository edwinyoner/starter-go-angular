import { Role } from './roles.models';

/**
 * Reglas de roles que el panel conoce de antemano para no ofrecer acciones
 * que la API va a rechazar. La API sigue siendo la que decide: esto solo
 * evita botones que no llevan a nada.
 */

/** Hay algo que editar: el nombre (si no es del sistema) o los permisos. */
export function canEditRole(r: Role): boolean {
  return !r.systemRole || r.permissionsEditable;
}

/** Por qué no se puede editar (para el título del botón deshabilitado). */
export function editBlockedReason(r: Role): string | null {
  return canEditRole(r) ? null : 'Es un rol del sistema: no se puede editar';
}

/** Ni roles del sistema ni roles con usuarios. */
export function canDeleteRole(r: Role): boolean {
  return !r.systemRole && r.userCount === 0;
}

/** Por qué no se puede eliminar (para el título del botón). */
export function deleteBlockedReason(r: Role): string | null {
  if (r.systemRole) return 'Es un rol del sistema: no se puede eliminar';
  if (r.userCount > 0) return `Asignado a ${usersLabel(r.userCount)}: quítalo antes de eliminarlo`;
  return null;
}

/** Desactivar dejaría a sus usuarios sin poder entrar con él. */
export function deactivateBlockedReason(r: Role): string | null {
  if (r.systemRole) return 'Es un rol del sistema: no se puede desactivar.';
  if (r.userCount > 0) return `Está asignado a ${usersLabel(r.userCount)}: quítalo antes de desactivarlo.`;
  return null;
}

export function usersLabel(n: number): string {
  return n === 1 ? '1 usuario' : `${n} usuarios`;
}

/**
 * Misma normalización que el backend (roles.NormalizeName), solo para mostrar
 * cómo quedará el nombre: "jefe de caja" -> "JEFE_DE_CAJA".
 */
export function normalizeRoleName(raw: string): string {
  return raw.trim().toUpperCase().replace(/\s+/g, '_');
}
