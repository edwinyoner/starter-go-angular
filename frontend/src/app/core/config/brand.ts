/**
 * Marca de RESPALDO del panel. La marca real (nombre comercial, nombre del
 * sistema, eslogan, iniciales y logo) viene de la tabla company por GET /company/public y la
 * mantiene BrandService. Estos valores solo se ven si la API no responde al
 * arrancar, para que el login nunca quede sin nombre.
 */
export const BRAND = {
  /** Nombre comercial de la empresa: pie con los derechos. */
  name: 'Starter',
  /** Nombre del sistema: menú, login sin logo y título de la pestaña. */
  systemName: 'System',
  /** Iniciales del sistema, con el menú minimizado. */
  initials: 'SY',
  /** Texto bajo el nombre. */
  tagline: 'Panel administrativo',
  /**
   * Quien desarrolla el sistema. El pie muestra "Desarrollado por ..." solo
   * si la empresa (cliente) es otra; los derechos son siempre de la empresa.
   */
  owner: 'Winner Systems',
} as const;
