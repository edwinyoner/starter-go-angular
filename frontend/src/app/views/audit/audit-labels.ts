import { AuditLog } from './audit.models';

/**
 * Cómo se muestra la auditoría: textos legibles para cada acción y campo.
 *
 * Para un módulo nuevo de un cliente, agregar aquí sus acciones, su entidad y
 * sus campos. Si se olvida, igual se ve (con el nombre técnico).
 */
export type Tone = 'create' | 'edit' | 'delete' | 'view' | 'other';

interface ActionInfo {
  label: string;
  icon: string;
  tone: Tone;
}

export const ACTIONS: Record<string, ActionInfo> = {
  'user.create': { label: 'Creó un usuario', icon: 'fa-solid fa-user-plus', tone: 'create' },
  'user.update': { label: 'Editó un usuario', icon: 'fa-solid fa-user-pen', tone: 'edit' },
  'user.delete': { label: 'Eliminó un usuario', icon: 'fa-solid fa-user-xmark', tone: 'delete' },
  'user.restore': { label: 'Restauró un usuario', icon: 'fa-solid fa-trash-arrow-up', tone: 'create' },
  'user.credentials_send': { label: 'Envió nuevas credenciales', icon: 'fa-solid fa-paper-plane', tone: 'view' },
  'user.profile_update': { label: 'Editó su perfil', icon: 'fa-solid fa-id-badge', tone: 'edit' },
  'user.picture_update': { label: 'Cambió su foto', icon: 'fa-solid fa-camera', tone: 'edit' },
  'user.picture_remove': { label: 'Quitó su foto', icon: 'fa-solid fa-camera', tone: 'delete' },
  'user.password_change': { label: 'Cambió su contraseña', icon: 'fa-solid fa-key', tone: 'edit' },
  'role.create': { label: 'Creó un rol', icon: 'fa-solid fa-shield-halved', tone: 'create' },
  'role.update': { label: 'Editó un rol', icon: 'fa-solid fa-pen', tone: 'edit' },
  'role.delete': { label: 'Eliminó un rol', icon: 'fa-solid fa-trash', tone: 'delete' },
  'role.restore': { label: 'Restauró un rol', icon: 'fa-solid fa-trash-arrow-up', tone: 'create' },
  'company.update': { label: 'Editó los datos de la empresa', icon: 'fa-solid fa-building', tone: 'edit' },
  'company.logo_update': { label: 'Cambió el logo', icon: 'fa-solid fa-image', tone: 'edit' },
  'company.logo_remove': { label: 'Quitó el logo', icon: 'fa-solid fa-image', tone: 'delete' },
  'auth.login': { label: 'Inició sesión', icon: 'fa-solid fa-right-to-bracket', tone: 'view' },
  'auth.role_switch': { label: 'Cambió de perfil', icon: 'fa-solid fa-shield-halved', tone: 'view' },
  'auth.logout': { label: 'Cerró sesión', icon: 'fa-solid fa-right-from-bracket', tone: 'other' },
  'account.email_verify': { label: 'Verificó su correo', icon: 'fa-solid fa-envelope-circle-check', tone: 'create' },
  'account.password_reset': { label: 'Restableció su contraseña', icon: 'fa-solid fa-key', tone: 'edit' },
};

/** Grupos del filtro de acciones (prefijo de la acción -> título). */
export const ACTION_GROUPS: Record<string, string> = {
  user: 'Usuarios',
  role: 'Roles',
  company: 'Empresa',
  auth: 'Sesión',
  account: 'Cuenta',
};

export const ENTITIES: Record<string, string> = {
  users: 'Usuario',
  roles: 'Rol',
  company: 'Empresa',
};

const FIELDS: Record<string, string> = {
  first_name: 'Nombres',
  last_name: 'Apellidos',
  email: 'Correo',
  phone_number: 'Celular',
  status: 'Estado',
  email_verified: 'Correo verificado',
  roles: 'Roles',
  name: 'Nombre',
  description: 'Descripción',
  permissions_added: 'Permisos agregados',
  permissions_removed: 'Permisos quitados',
  legal_name: 'Razón social',
  trade_name: 'Nombre comercial',
  system_name: 'Nombre del sistema',
  tax_id: 'RUC',
  tagline: 'Eslogan',
  country: 'País',
  department: 'Departamento',
  province: 'Provincia',
  district: 'Distrito',
  fiscal_address: 'Domicilio fiscal',
  phone: 'Teléfono',
  website: 'Sitio web',
  timezone: 'Zona horaria',
  remember_me: 'Recordarme',
  active_role: 'Perfil',
};

export function actionInfo(action: string): ActionInfo {
  return ACTIONS[action] ?? { label: action, icon: 'fa-solid fa-circle-info', tone: 'other' };
}

export function fieldLabel(field: string): string {
  return FIELDS[field] ?? field.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase());
}

/** "Usuario N.° 5", "Empresa". */
export function targetLabel(log: Pick<AuditLog, 'entity' | 'entityId'>): string {
  const name = ENTITIES[log.entity] ?? log.entity;
  return log.entity === 'company' || log.entityId === null ? name : `${name} N.° ${log.entityId}`;
}

/** Quién lo hizo: su nombre actual, o el correo de ese momento, o el sistema. */
export function actorLabel(log: Pick<AuditLog, 'actorName' | 'actorEmail'>): string {
  return log.actorName ?? log.actorEmail ?? 'Sistema';
}

/** Un valor guardado, en texto para mostrar. */
export function formatValue(field: string, value: unknown): string {
  if (value === null || value === undefined || value === '') return '—';
  if (typeof value === 'boolean') {
    return field === 'status' ? (value ? 'Activo' : 'Inactivo') : value ? 'Sí' : 'No';
  }
  if (Array.isArray(value)) return value.length ? value.map(String).join(', ') : '—';
  return String(value);
}

export interface ChangeRow {
  field: string;
  label: string;
  /** null en los datos sueltos (sin antes y después). */
  before: string | null;
  after: string;
}

/** Convierte "changes" en filas Campo | Antes | Después. */
export function changeRows(changes: AuditLog['changes']): ChangeRow[] {
  if (!changes) return [];
  return Object.entries(changes).map(([field, v]) => {
    const pair = Array.isArray(v) && v.length === 2 && isPairField(field);
    return {
      field,
      label: fieldLabel(field),
      before: pair ? formatValue(field, v[0]) : null,
      after: formatValue(field, pair ? v[1] : v),
    };
  });
}

/** Los datos sueltos nunca son [antes, después] aunque sean listas de 2. */
function isPairField(field: string): boolean {
  return !['permissions_added', 'permissions_removed', 'remember_me'].includes(field);
}

/** Navegador a partir del user agent (lo suficiente para reconocerlo). */
export function browserLabel(ua: string | null): string {
  if (!ua) return '—';
  const os = /Windows/.test(ua) ? 'Windows' : /Android/.test(ua) ? 'Android' : /iPhone|iPad/.test(ua) ? 'iOS' : /Mac OS/.test(ua) ? 'macOS' : /Linux/.test(ua) ? 'Linux' : '';
  const browser = /Edg\//.test(ua) ? 'Edge' : /OPR\//.test(ua) ? 'Opera' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : 'Otro';
  return os ? `${browser} en ${os}` : browser;
}
