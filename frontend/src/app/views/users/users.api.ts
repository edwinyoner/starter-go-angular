import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';

import { environment } from '../../../environments/environment';
import { UserRole } from '../../core/auth/current-user.service';
import { Page, toParams } from '../../shared/data/page';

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

const API = environment.apiUrl;

@Injectable({ providedIn: 'root' })
export class UsersApi {
  private readonly http = inject(HttpClient);

  list(q: UserQuery): Observable<Page<User>> {
    return this.http.get<Page<User>>(`${API}/users`, { params: toParams({ ...q, deleted: q.deleted || null }) });
  }

  get(id: number): Observable<User> {
    return this.http.get<User>(`${API}/users/${id}`);
  }

  create(body: CreateUser): Observable<User> {
    return this.http.post<User>(`${API}/users`, body);
  }

  update(id: number, body: UpdateUser): Observable<User> {
    return this.http.put<User>(`${API}/users/${id}`, body);
  }

  delete(id: number): Observable<string> {
    return this.http.delete<{ message: string }>(`${API}/users/${id}`).pipe(map((r) => r.message));
  }

  restore(id: number): Observable<User> {
    return this.http.post<User>(`${API}/users/${id}/restore`, {});
  }

  /** Fija la contraseña y la envía por correo (con enlace de verificación si falta verificar). */
  resendCredentials(id: number, password: string): Observable<string> {
    return this.http
      .post<{ message: string }>(`${API}/users/${id}/resend-credentials`, { password })
      .pipe(map((r) => r.message));
  }

  setPicture(id: number, file: File): Observable<User> {
    const form = new FormData();
    form.append('file', file);
    return this.http.put<User>(`${API}/users/${id}/picture`, form);
  }

  removePicture(id: number): Observable<User> {
    return this.http.delete<User>(`${API}/users/${id}/picture`);
  }

  /** Roles activos para asignar. */
  roles(): Observable<RoleOption[]> {
    return this.http.get<RoleOption[]>(`${API}/roles/all`);
  }
}
