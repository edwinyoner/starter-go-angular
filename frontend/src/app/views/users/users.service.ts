import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';

import { environment } from '../../../environments/environment';
import { Page, toParams } from '../../shared/data/page';
import { CreateUser, RoleOption, UpdateUser, User, UserQuery } from './users.models';

const API = environment.apiUrl;

@Injectable({ providedIn: 'root' })
export class UsersService {
  private readonly http = inject(HttpClient);

  list(q: UserQuery): Observable<Page<User>> {
    // Siempre por id (también en la papelera): el panel solo invierte el sentido.
    return this.http.get<Page<User>>(`${API}/users`, { params: toParams({ ...q, sortBy: 'id', deleted: q.deleted || null }) });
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

  /** Roles activos para asignar. */
  roles(): Observable<RoleOption[]> {
    return this.http.get<RoleOption[]>(`${API}/roles/all`);
  }
}
