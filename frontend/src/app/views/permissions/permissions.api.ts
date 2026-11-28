import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { environment } from '../../../environments/environment';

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

const API = environment.apiUrl;

@Injectable({ providedIn: 'root' })
export class PermissionsApi {
  private readonly http = inject(HttpClient);

  /** Todo el catálogo (sin paginar): es corto y la matriz lo necesita entero. */
  all(): Observable<Permission[]> {
    return this.http.get<Permission[]>(`${API}/permissions/all`);
  }
}
