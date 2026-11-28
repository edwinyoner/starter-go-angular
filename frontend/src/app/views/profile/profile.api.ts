import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';

import { environment } from '../../../environments/environment';

export interface UpdateProfile {
  firstName: string;
  lastName: string;
  /** Cadena vacía = quitar el celular. */
  phoneNumber: string;
}

export interface ChangePassword {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
}

const API = environment.apiUrl;

/**
 * "Mi perfil": rutas de /auth que solo piden sesión (cada uno se edita a sí
 * mismo). El correo, el estado y los roles no están aquí: solo los cambia un
 * administrador desde Usuarios.
 *
 * Las respuestas no se usan para el estado: después de cada cambio se vuelve
 * a pedir /users/me, que es la única fuente de datos del usuario actual.
 */
@Injectable({ providedIn: 'root' })
export class ProfileApi {
  private readonly http = inject(HttpClient);

  update(body: UpdateProfile): Observable<void> {
    return this.http.put(`${API}/auth/profile`, body).pipe(map(() => undefined));
  }

  /** La API cierra todas las sesiones del usuario, incluida esta. */
  changePassword(body: ChangePassword): Observable<string> {
    return this.http
      .post<{ message: string }>(`${API}/auth/change-password`, body)
      .pipe(map((r) => r.message));
  }

  setPicture(file: File): Observable<void> {
    const form = new FormData();
    form.append('file', file);
    return this.http.put(`${API}/auth/profile/picture`, form).pipe(map(() => undefined));
  }

  removePicture(): Observable<void> {
    return this.http.delete(`${API}/auth/profile/picture`).pipe(map(() => undefined));
  }
}
