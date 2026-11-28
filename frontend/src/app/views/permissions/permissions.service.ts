import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { Permission } from './permissions.models';

const API = environment.apiUrl;

@Injectable({ providedIn: 'root' })
export class PermissionsService {
  private readonly http = inject(HttpClient);

  /** Todo el catálogo (sin paginar): es corto y la matriz lo necesita entero. */
  all(): Observable<Permission[]> {
    return this.http.get<Permission[]>(`${API}/permissions/all`);
  }
}
