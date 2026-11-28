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
    items: [{ label: 'Dashboard', icon: 'fa-solid fa-gauge-high', route: '/dashboard' }],
  },
  {
    title: 'Gestión de accesos',
    items: [
      { label: 'Usuarios', icon: 'fa-solid fa-users', route: '/users', permissions: ['users.read'] },
      { label: 'Roles', icon: 'fa-solid fa-shield-halved', route: '/roles', permissions: ['roles.read'] },
      { label: 'Permisos', icon: 'fa-solid fa-lock', route: '/permissions', permissions: ['permissions.read'] },
    ],
  },
  {
    title: 'Configuración',
    items: [{ label: 'Empresa', icon: 'fa-solid fa-building', route: '/company', permissions: ['company.read'] }],
  },
  {
    title: 'Mi cuenta',
    items: [{ label: 'Mi perfil', icon: 'fa-solid fa-id-badge', route: '/profile' }],
  },
];

/** Opciones solo para desarrollo (no aparecen en producción). */
export const DEV_NAV: NavSection = {
  title: 'Desarrollo',
  items: [{ label: 'Guía de estilos', icon: 'fa-solid fa-palette', route: '/design-system' }],
};
