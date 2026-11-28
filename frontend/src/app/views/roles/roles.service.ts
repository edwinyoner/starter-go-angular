import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { Page, toParams } from '../../shared/data/page';
import { CreateRole, Role, RoleQuery, UpdateRole } from './roles.models';

const API = environment.apiUrl;

@Injectable({ providedIn: 'root' })
export class RolesService {
  private readonly http = inject(HttpClient);

  list(q: RoleQuery): Observable<Page<Role>> {
    // La papelera ignora el filtro de estado (el backend también). El orden
    // siempre es por id; sortDirection viaja siempre, también en la papelera.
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
