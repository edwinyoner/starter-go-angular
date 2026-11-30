import { HttpClient, HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Injectable, NgZone, inject } from '@angular/core';
import { Router } from '@angular/router';
import { Observable, catchError, finalize, map, of, shareReplay, switchMap, tap, throwError } from 'rxjs';

import { environment } from '../../../environments/environment';
import { CurrentUserService } from './current-user.service';
import { CurrentUser, LoginRequest, SessionResponse } from './auth.models';
import { SessionEndReason, isSessionEndReason, isSilent } from './session-end';
import { TokenStorage } from './token-storage';
import { isIdle, markActivity } from './idle';
import { rememberRole } from './remembered-login';

const API = environment.apiUrl;

/**
 * Inicio, renovación y cierre de sesión.
 *
 * Reglas que resuelve este servicio:
 *   1. Un solo refresh a la vez: si cinco peticiones reciben 401 juntas,
 *      todas esperan el MISMO refresh (si cada una rotara el token, la API
 *      lo tomaría como reuso y cerraría la sesión).
 *   2. Toda sesión que termina pasa por endSession(motivo): se borran los
 *      tokens y el usuario, y el login muestra el motivo.
 *   3. Pestañas: si otra pestaña cierra o inicia sesión, esta se entera por
 *      el evento "storage" del navegador.
 */
@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly router = inject(Router);
  private readonly zone = inject(NgZone);
  private readonly tokens = inject(TokenStorage);
  private readonly currentUser = inject(CurrentUserService);

  private refreshInFlight: Observable<string> | null = null;
  /** Motivo pendiente de mostrar cuando el cierre ocurre antes de la primera navegación. */
  private pendingReason: SessionEndReason | null = null;

  constructor() {
    window.addEventListener('storage', (e) => {
      if (e.key !== TokenStorage.SESSION_KEY && e.key !== null) return;
      this.zone.run(() => this.onOtherTabChange());
    });
  }

  /** Roles activos para el selector del login (endpoint público). */
  loginRoles(): Observable<string[]> {
    return this.http.get<string[]>(`${API}/auth/login-roles`);
  }

  /** captchaToken: el del proveedor (CaptchaService), si hay captcha activo. */
  login(req: LoginRequest, captchaToken: string | null = null): Observable<CurrentUser> {
    const headers = captchaToken ? new HttpHeaders({ 'X-Captcha-Token': captchaToken }) : undefined;
    return this.http.post<SessionResponse>(`${API}/auth/login`, req, { headers }).pipe(
      tap((s) => {
        this.tokens.start(s.accessToken, s.refreshToken, req.rememberMe);
        // La inactividad se cuenta desde el inicio de sesión.
        markActivity();
      }),
      switchMap(() => this.loadMe()),
    );
  }

  /**
   * Cambia el rol activo sin cerrar sesión. La API cierra la sesión actual y
   * abre otra con el rol elegido (mismo vencimiento: "Recordarme" sigue igual),
   * así que se guardan los tokens nuevos y se recarga el usuario: menú,
   * permisos y botones se ajustan solos. Las demás pestañas se enteran por el
   * evento "storage" (regla 3).
   */
  switchRole(roleId: number): Observable<CurrentUser> {
    const refreshToken = this.tokens.refresh();
    if (!refreshToken) return throwError(() => new Error('sin sesión'));
    return this.http.post<SessionResponse>(`${API}/auth/switch-role`, { refreshToken, roleId }).pipe(
      tap((s) => this.tokens.save(s.accessToken, s.refreshToken)),
      switchMap(() => this.loadMe()),
      tap((u) => rememberRole(u.email, u.activeRole)),
    );
  }

  /** Datos, rol activo y permisos actuales. Actualiza CurrentUserService. */
  loadMe(): Observable<CurrentUser> {
    return this.http.get<CurrentUser>(`${API}/users/me`).pipe(tap((u) => this.currentUser.set(u)));
  }

  /**
   * Al abrir el panel: si hay tokens guardados, recupera al usuario. Si la
   * sesión ya no vale, el interceptor llama a endSession y aquí se sigue sin
   * usuario (el guard llevará al login con el motivo).
   */
  restore(): Observable<void> {
    // Sesión sin "Recordarme" y el navegador se cerró: termina aquí, en
    // silencio (no es un error que haya que explicar), y se revoca en la API.
    // Lo mismo si la última actividad fue hace más de 15 minutos (PC
    // suspendida o navegador cerrado con "Recordarme"): ver idle.ts.
    if (this.tokens.closedWithBrowser() || (this.tokens.refresh() && isIdle())) {
      this.revoke();
      this.tokens.clear();
      return of(undefined);
    }
    if (!this.tokens.refresh()) return of(undefined);
    return this.loadMe().pipe(
      map(() => undefined),
      catchError(() => of(undefined)),
    );
  }

  /**
   * Renueva el access token. Devuelve el nuevo. Si ya hay un refresh en
   * curso, devuelve ese mismo (regla 1).
   */
  refresh(): Observable<string> {
    if (this.refreshInFlight) return this.refreshInFlight;
    const refreshToken = this.tokens.refresh();
    if (!refreshToken) {
      this.endSession('SESSION_EXPIRED');
      return throwError(() => new Error('sin sesión'));
    }
    this.refreshInFlight = this.http.post<SessionResponse>(`${API}/auth/refresh`, { refreshToken }).pipe(
      tap((s) => this.tokens.save(s.accessToken, s.refreshToken)),
      map((s) => s.accessToken),
      catchError((err: unknown) => {
        // Sin conexión no se cierra la sesión: el siguiente intento puede funcionar.
        if (err instanceof HttpErrorResponse && err.status === 401) {
          const code = (err.error as { code?: unknown } | null)?.code;
          this.endSession(isSessionEndReason(code) ? code : 'SESSION_EXPIRED');
        }
        return throwError(() => err);
      }),
      finalize(() => (this.refreshInFlight = null)),
      shareReplay({ bufferSize: 1, refCount: false }),
    );
    return this.refreshInFlight;
  }

  /** Cierre voluntario: revoca el refresh en la API y limpia, aunque la API falle. */
  logout(): void {
    this.revoke();
    this.endSession('LOGGED_OUT');
  }

  /** Cierre por inactividad (IdleWatch): igual que logout, pero sin mensaje. */
  logoutIdle(): void {
    this.revoke();
    this.endSession('IDLE');
  }

  /** Revoca el refresh token en la API (sin esperar: si falla, vence solo). */
  private revoke(): void {
    const refreshToken = this.tokens.refresh();
    if (refreshToken) {
      this.http.post(`${API}/auth/logout`, { refreshToken }).subscribe({ error: () => undefined });
    }
  }

  /** Regla 2: único punto donde termina una sesión. */
  endSession(reason: SessionEndReason): void {
    const wasLoggedIn = this.currentUser.isLoggedIn() || this.tokens.refresh() !== null;
    this.tokens.clear();
    this.currentUser.set(null);
    if (!wasLoggedIn) return;
    // Un motivo silencioso (inactividad) no viaja en la URL: el login no muestra nada.
    const shown = isSilent(reason) ? null : reason;
    if (this.router.navigated) {
      void this.router.navigate(['/login'], { queryParams: { reason: shown } });
    } else {
      this.pendingReason = shown;
    }
  }

  /** El guard lo usa para mostrar el motivo cuando el cierre ocurrió al arrancar. */
  takePendingReason(): SessionEndReason | null {
    const r = this.pendingReason;
    this.pendingReason = null;
    return r;
  }

  /** Regla 3. */
  private onOtherTabChange(): void {
    const hasSession = this.tokens.refresh() !== null;
    if (!hasSession && this.currentUser.isLoggedIn()) {
      this.currentUser.set(null);
      // Si la cerró la inactividad (en otra pestaña), tampoco se muestra nada.
      void this.router.navigate(['/login'], { queryParams: { reason: isIdle() ? null : 'OTHER_TAB' } });
    } else if (hasSession && !this.currentUser.isLoggedIn()) {
      // Otra pestaña inició sesión: esta entra también.
      this.loadMe().subscribe({
        next: () => void this.router.navigateByUrl('/dashboard'),
        error: () => undefined,
      });
    } else if (hasSession) {
      // Otra pestaña entró con otra cuenta o rol: recargar el usuario.
      this.loadMe().subscribe({ error: () => undefined });
    }
  }
}
