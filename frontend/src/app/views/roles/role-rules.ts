import { Role } from './roles.models';

/**
 * Reglas de roles que el panel conoce de antemano para no ofrecer acciones
 * que la API va a rechazar. La API sigue siendo la que decide: esto solo
 * evita botones que no llevan a nada.
 */

/** El rol con acceso total; sus permisos solo los cambia quien entró con él. */
export const ADMIN_ROLE = 'ADMIN';

/**
 * ¿Se puede editar? Todos los roles, incluidos los del sistema (en ellos solo
 * cambian los permisos). El rol ADMIN, solo con ADMIN como rol activo.
 */
export function canEditRole(r: Role, activeRole: string): boolean {
  return r.name !== ADMIN_ROLE || activeRole === ADMIN_ROLE;
}

/** Por qué no se puede editar (para el título del botón deshabilitado). */
export function editBlockedReason(r: Role, activeRole: string): string | null {
  return canEditRole(r, activeRole) ? null : 'No tienes permiso suficiente para editar este rol';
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
