/**
 * Marca del panel. Cada proyecto de cliente cambia estos valores (y los
 * colores en src/styles/tokens.css); ningún componente tiene el nombre fijo.
 */
export const BRAND = {
  /** Nombre visible en el menú, el login y el título de la pestaña. */
  name: 'Starter',
  /** Iniciales que se muestran con el menú minimizado. */
  initials: 'ST',
  /** Texto bajo el nombre. */
  tagline: 'Panel administrativo',
  /** Titular de los derechos en el pie de página. */
  owner: 'Winner Systems',
} as const;
