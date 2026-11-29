/**
 * Menú lateral. Cada opción declara los permisos que necesita: el menú se
 * filtra con CurrentUserService y se recalcula en vivo si cambian.
 *
 * Para un módulo nuevo de un cliente, basta con agregar aquí su opción.
 */
export interface NavItem {
  label: string;
  icon: string; // clase de Font Awesome, p. ej. "fa-solid fa-user"
  route: string;
  /** Color del ícono (cualquier color CSS). Sin él, el primario de la marca. */
  color?: string;
  /** Permisos requeridos (todos). Sin permisos = visible para cualquier sesión. */
  permissions?: string[];
}

export interface NavSection {
  title: string;
  items: NavItem[];
}

export const NAV: NavSection[] = [
  {
    title: 'Panel principal',
    items: [{ label: 'Dashboard', icon: 'fa-solid fa-gauge-high', route: '/dashboard', color: '#2563eb' }],
  },
  {
    title: 'Gestión de accesos',
    items: [
      { label: 'Usuarios', icon: 'fa-solid fa-users', route: '/users', color: '#0891b2', permissions: ['users.read'] },
      { label: 'Roles', icon: 'fa-solid fa-shield-halved', route: '/roles', color: '#16a34a', permissions: ['roles.read'] },
      { label: 'Permisos', icon: 'fa-solid fa-lock', route: '/permissions', color: '#d97706', permissions: ['permissions.read'] },
    ],
  },
  {
    title: 'Configuración',
    items: [
      { label: 'Empresa', icon: 'fa-solid fa-building', route: '/company', color: '#64748b', permissions: ['company.read'] },
      { label: 'Auditoría', icon: 'fa-solid fa-clipboard-list', route: '/audit', color: '#7c3aed', permissions: ['audit.read'] },
    ],
  },
  {
    title: 'Mi cuenta',
    items: [{ label: 'Mi perfil', icon: 'fa-solid fa-id-badge', route: '/profile', color: '#0ea5e9' }],
  },
];

/** Opciones solo para desarrollo (no aparecen en producción). */
export const DEV_NAV: NavSection = {
  title: 'Desarrollo',
  items: [{ label: 'Guía de estilos', icon: 'fa-solid fa-palette', route: '/design-system', color: '#e11d48' }],
};
