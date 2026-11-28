import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';

import { environment } from '../../../environments/environment';

interface MessageResponse {
  message: string;
}

const API = environment.apiUrl;

/**
 * Enlaces de cuenta (rutas públicas de la API): verificar correo y recuperar
 * contraseña. Cada método devuelve el mensaje de la API para mostrarlo tal cual.
 */
@Injectable({ providedIn: 'root' })
export class AccountService {
  private readonly http = inject(HttpClient);

  verifyEmail(token: string): Observable<string> {
    const params = new HttpParams().set('token', token);
    return this.http.get<MessageResponse>(`${API}/auth/verify-email`, { params }).pipe(map((r) => r.message));
  }

  /** La API responde igual exista o no el correo (no revela cuentas). */
  resendVerification(email: string): Observable<string> {
    return this.http.post<MessageResponse>(`${API}/auth/resend-verification`, { email }).pipe(map((r) => r.message));
  }

  /** La API responde igual exista o no el correo (no revela cuentas). */
  forgotPassword(email: string): Observable<string> {
    return this.http.post<MessageResponse>(`${API}/auth/forgot-password`, { email }).pipe(map((r) => r.message));
  }

  resetPassword(token: string, newPassword: string, confirmPassword: string): Observable<string> {
    return this.http
      .post<MessageResponse>(`${API}/auth/reset-password`, { token, newPassword, confirmPassword })
      .pipe(map((r) => r.message));
  }
}
