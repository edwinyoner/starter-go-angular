// Modelos del módulo roles: la forma de los datos que intercambia con la API.
// Solo tipos (sin lógica); el servicio y las pantallas los importan de aquí.

import { Permission } from '../permissions/permissions.models';

/** Rol tal como lo devuelve la API. */
export interface Role {
  id: number;
  name: string; // normalizado por el backend: "JEFE_DE_CAJA"
  description: string | null;
  status: boolean;
  /** Rol del sistema (ADMIN): no se renombra, desactiva ni elimina (sus permisos sí se editan). */
  systemRole: boolean;
  permissionsEditable: boolean;
  /** Permisos que no se le pueden quitar (en ADMIN: usuarios, roles y permisos). */
  lockedPermissions: string[];
  userCount: number;
  permissions: Permission[];
  createdAt: string;
  updatedAt: string;
  deletedAt: string | null;
}

export interface RoleQuery {
  search: string;
  status: boolean | null;
  /** Orden por id (columna N.°): asc por defecto (el primero arriba). */
  sortDirection: 'asc' | 'desc';
  page: number;
  size: number;
  deleted: boolean;
}

export interface CreateRole {
  name: string;
  description: string | null;
  permissionIds: number[];
}

/** Edición parcial: solo viajan los campos que cambiaron. */
export type UpdateRole = Partial<CreateRole & { status: boolean }>;
