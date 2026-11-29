import { Permission } from './permissions.models';

/**
 * Cómo se muestran los permisos en el panel: agrupados por módulo, con un
 * nombre legible y las acciones en un orden fijo (ver, crear, editar...).
 *
 * Para un módulo nuevo de un cliente (p. ej. "productos"), basta con agregar
 * aquí su nombre e ícono. Si se olvida, igual aparece: con el nombre técnico
 * capitalizado y un ícono genérico, al final de la lista.
 */
interface ModuleInfo {
  label: string;
  icon: string; // clase de Font Awesome
}

const MODULES: Record<string, ModuleInfo> = {
  users: { label: 'Usuarios', icon: 'fa-solid fa-users' },
  roles: { label: 'Roles', icon: 'fa-solid fa-shield-halved' },
  permissions: { label: 'Permisos', icon: 'fa-solid fa-lock' },
  company: { label: 'Empresa', icon: 'fa-solid fa-building' },
  audit: { label: 'Auditoría', icon: 'fa-solid fa-clipboard-list' },
};
const MODULE_ORDER = Object.keys(MODULES);

const ACTION_ORDER = ['read', 'create', 'update', 'delete', 'restore'];
const ACTION_LABELS: Record<string, string> = {
  read: 'Ver',
  create: 'Crear',
  update: 'Editar',
  delete: 'Eliminar',
  restore: 'Ver papelera y restaurar',
  export: 'Exportar',
};

export interface PermissionGroup {
  module: string;
  label: string;
  icon: string;
  permissions: Permission[];
}

/** "users.create" -> "create" */
export function actionOf(p: Pick<Permission, 'name'>): string {
  return p.name.split('.').slice(1).join('.');
}

/** "users.create" -> "Crear" (o la acción tal cual si no está en la tabla). */
export function actionLabel(p: Pick<Permission, 'name'>): string {
  const action = actionOf(p);
  return ACTION_LABELS[action] ?? action.replace(/[-_]/g, ' ');
}

export function moduleInfo(module: string): ModuleInfo {
  return (
    MODULES[module] ?? {
      label: module.replace(/[-_]/g, ' ').replace(/^./, (c) => c.toUpperCase()),
      icon: 'fa-solid fa-folder-open',
    }
  );
}

/** Posición en una lista; lo que no está va al final. */
const rank = (list: string[], value: string) => {
  const i = list.indexOf(value);
  return i === -1 ? list.length : i;
};

/**
 * Agrupa por módulo. Los módulos conocidos salen en el orden de MODULES y los
 * demás después, por nombre; dentro de cada uno, las acciones en ACTION_ORDER.
 */
export function groupByModule(permissions: readonly Permission[]): PermissionGroup[] {
  const byModule = new Map<string, Permission[]>();
  for (const p of permissions) {
    const module = p.module || p.name.split('.')[0];
    byModule.set(module, [...(byModule.get(module) ?? []), p]);
  }
  return [...byModule.entries()]
    .map(([module, perms]) => ({
      module,
      ...moduleInfo(module),
      permissions: [...perms].sort(
        (a, b) => rank(ACTION_ORDER, actionOf(a)) - rank(ACTION_ORDER, actionOf(b)) || a.name.localeCompare(b.name),
      ),
    }))
    .sort((a, b) => rank(MODULE_ORDER, a.module) - rank(MODULE_ORDER, b.module) || a.module.localeCompare(b.module));
}

/** Texto sin tildes ni mayúsculas, para buscar "eliminacion" y encontrar "Eliminación". */
export function normalize(text: string): string {
  return text.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
}

/** ¿El permiso coincide con la búsqueda? Busca en módulo, acción, código y descripción. */
export function matches(p: Permission, search: string): boolean {
  const term = normalize(search.trim());
  if (!term) return true;
  const haystack = normalize(
    [moduleInfo(p.module).label, actionLabel(p), p.name, p.description ?? ''].join(' '),
  );
  return term.split(/\s+/).every((t) => haystack.includes(t));
}
