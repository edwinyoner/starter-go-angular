// Modelos del módulo permissions: la forma de los datos que intercambia con la API.
// Solo tipos (sin lógica); el servicio y las pantallas los importan de aquí.

/**
 * Permiso del catálogo. Son de solo lectura: nacen en el seeder del backend
 * (internal/permissions/catalog.go) y aquí solo se consultan.
 */
export interface Permission {
  id: number;
  name: string; // "<modulo>.<accion>", p. ej. "users.create"
  description: string | null;
  module: string; // "users"
}
