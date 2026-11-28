import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { Page, toParams } from '../../shared/data/page';
import { Permission } from '../permissions/permissions.api';

/** Rol tal como lo devuelve la API. */
export interface Role {
  id: number;
  name: string; // normalizado por el backend: "JEFE_DE_CAJA"
  description: string | null;
  status: boolean;
  /** Rol del sistema (ADMIN): no se renombra, desactiva ni elimina. */
  systemRole: boolean;
  /** false solo en ADMIN: el seeder le concede siempre todos los permisos. */
  permissionsEditable: boolean;
  userCount: number;
  permissions: Permission[];
  createdAt: string;
  updatedAt: string;
  deletedAt: string | null;
}

export interface RoleQuery {
  search: string;
  status: boolean | null;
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

const API = environment.apiUrl;

@Injectable({ providedIn: 'root' })
export class RolesApi {
  private readonly http = inject(HttpClient);

  list(q: RoleQuery): Observable<Page<Role>> {
    // La papelera ignora el filtro de estado (el backend también).
    const params = toParams({ ...q, status: q.deleted ? null : q.status, deleted: q.deleted || null });
    return this.http.get<Page<Role>>(`${API}/roles`, { params });
  }

  /** Roles activos con sus permisos (para la matriz). Pide roles.read o users.read. */
  all(): Observable<Role[]> {
    return this.http.get<Role[]>(`${API}/roles/all`);
  }

  get(id: number): Observable<Role> {
    return this.http.get<Role>(`${API}/roles/${id}`);
  }

  create(body: CreateRole): Observable<Role> {
    return this.http.post<Role>(`${API}/roles`, body);
  }

  update(id: number, body: UpdateRole): Observable<Role> {
    return this.http.put<Role>(`${API}/roles/${id}`, body);
  }

  /** 204 sin cuerpo. */
  delete(id: number): Observable<void> {
    return this.http.delete<void>(`${API}/roles/${id}`);
  }

  restore(id: number): Observable<Role> {
    return this.http.post<Role>(`${API}/roles/${id}/restore`, {});
  }
}

/**
 * Misma normalización que el backend (roles.NormalizeName), solo para mostrar
 * cómo quedará el nombre: "jefe de caja" -> "JEFE_DE_CAJA".
 */
export function normalizeRoleName(raw: string): string {
  return raw.trim().toUpperCase().replace(/\s+/g, '_');
}
