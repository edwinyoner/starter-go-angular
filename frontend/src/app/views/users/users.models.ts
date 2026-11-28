// Modelos del módulo users: la forma de los datos que intercambia con la API.
// Solo tipos (sin lógica); el servicio y las pantallas los importan de aquí.

import { UserRole } from '../../core/auth/auth.models';

/** Usuario tal como lo devuelve la API. */
export interface User {
  id: number;
  firstName: string;
  lastName: string;
  fullName: string;
  email: string;
  phoneNumber: string | null;
  profilePicture: string | null;
  status: boolean;
  emailVerified: boolean;
  roles: UserRole[];
  createdAt: string;
  updatedAt: string;
  deletedAt: string | null;
}

export type UserSortBy = 'id' | 'firstName' | 'lastName' | 'email' | 'createdAt';

/** Filtros de la lista. null = sin filtrar. */
export interface UserQuery {
  search: string;
  status: boolean | null;
  emailVerified: boolean | null;
  roleId: number | null;
  sortBy: UserSortBy;
  sortDirection: 'asc' | 'desc';
  page: number;
  size: number;
  deleted: boolean;
}

export interface CreateUser {
  firstName: string;
  lastName: string;
  email: string;
  password: string;
  phoneNumber: string | null;
  roles: string[];
}

/** Edición parcial: solo viajan los campos que cambiaron. */
export type UpdateUser = Partial<Omit<CreateUser, 'password'> & { status: boolean }>;

/** Rol para los selectores (GET /roles/all). */
export interface RoleOption {
  id: number;
  name: string;
  description: string | null;
  systemRole: boolean;
}
