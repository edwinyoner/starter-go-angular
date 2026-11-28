import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { environment } from '../../../environments/environment';
import { authInterceptor } from './auth.interceptor';
import { AuthService } from './auth.service';
import { CurrentUserService } from './current-user.service';
import { CurrentUser } from './auth.models';
import { TokenStorage } from './token-storage';

const API = environment.apiUrl;

const me: CurrentUser = {
  id: 1,
  firstName: 'Ana',
  lastName: 'Prueba',
  fullName: 'Ana Prueba',
  email: 'ana@test.local',
  phoneNumber: null,
  profilePicture: null,
  status: true,
  emailVerified: true,
  roles: [],
  activeRole: 'ADMIN',
  activePermissions: ['users.read'],
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

function session(access: string, refresh: string) {
  return { accessToken: access, refreshToken: refresh, tokenType: 'Bearer', expiresIn: 1800, activeRole: 'ADMIN' };
}

describe('authInterceptor', () => {
  let http: HttpClient;
  let ctrl: HttpTestingController;
  let tokens: TokenStorage;
  let auth: AuthService;
  let currentUser: CurrentUserService;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpClient);
    ctrl = TestBed.inject(HttpTestingController);
    tokens = TestBed.inject(TokenStorage);
    auth = TestBed.inject(AuthService);
    currentUser = TestBed.inject(CurrentUserService);
    tokens.save('acceso-1', 'refresh-1');
    currentUser.set(me);
  });

  afterEach(() => ctrl.verify());

  it('agrega el token solo a la API y no a las rutas públicas', () => {
    http.get(`${API}/users`).subscribe();
    http.get('https://otro.sitio/datos').subscribe();
    http.post(`${API}/auth/forgot-password`, {}).subscribe();

    expect(ctrl.expectOne(`${API}/users`).request.headers.get('Authorization')).toBe('Bearer acceso-1');
    expect(ctrl.expectOne('https://otro.sitio/datos').request.headers.has('Authorization')).toBe(false);
    expect(ctrl.expectOne(`${API}/auth/forgot-password`).request.headers.has('Authorization')).toBe(false);
  });

  it('con 401 SESSION_EXPIRED renueva UNA vez para varias peticiones y las repite', () => {
    const results: string[] = [];
    for (const path of ['/a', '/b', '/c']) {
      http.get<string>(`${API}${path}`).subscribe((r) => results.push(r));
    }
    for (const path of ['/a', '/b', '/c']) {
      ctrl.expectOne(`${API}${path}`).flush({ code: 'SESSION_EXPIRED', message: 'x' }, { status: 401, statusText: '' });
    }

    const refresh = ctrl.expectOne(`${API}/auth/refresh`); // falla si hubo más de uno
    expect(refresh.request.body).toEqual({ refreshToken: 'refresh-1' });
    refresh.flush(session('acceso-2', 'refresh-2'));

    for (const path of ['/a', '/b', '/c']) {
      const retry = ctrl.expectOne(`${API}${path}`);
      expect(retry.request.headers.get('Authorization')).toBe('Bearer acceso-2');
      retry.flush(path);
    }
    expect(results.sort()).toEqual(['/a', '/b', '/c']);
    expect(tokens.refresh()).toBe('refresh-2');
  });

  it('si el token ya cambió mientras la petición viajaba, reintenta sin renovar', () => {
    http.get(`${API}/a`).subscribe();
    const first = ctrl.expectOne(`${API}/a`);
    tokens.save('acceso-nuevo', 'refresh-nuevo'); // otra pestaña renovó
    first.flush({ code: 'SESSION_EXPIRED', message: 'x' }, { status: 401, statusText: '' });

    expect(ctrl.expectOne(`${API}/a`).request.headers.get('Authorization')).toBe('Bearer acceso-nuevo');
    ctrl.expectNone(`${API}/auth/refresh`);
  });

  it('con otro motivo (PASSWORD_CHANGED) cierra la sesión sin renovar', () => {
    let failed = false;
    http.get(`${API}/users/me`).subscribe({ error: () => (failed = true) });
    ctrl.expectOne(`${API}/users/me`).flush({ code: 'PASSWORD_CHANGED', message: 'x' }, { status: 401, statusText: '' });

    ctrl.expectNone(`${API}/auth/refresh`);
    expect(failed).toBe(true);
    expect(tokens.refresh()).toBeNull();
    expect(currentUser.isLoggedIn()).toBe(false);
    expect(auth.takePendingReason()).toBe('PASSWORD_CHANGED');
  });

  it('si el refresh responde 401 con motivo, la sesión cierra con ese motivo', () => {
    http.get(`${API}/a`).subscribe({ error: () => undefined });
    ctrl.expectOne(`${API}/a`).flush({ code: 'SESSION_EXPIRED', message: 'x' }, { status: 401, statusText: '' });
    ctrl.expectOne(`${API}/auth/refresh`).flush({ code: 'ROLE_REMOVED', message: 'x' }, { status: 401, statusText: '' });

    expect(tokens.refresh()).toBeNull();
    expect(auth.takePendingReason()).toBe('ROLE_REMOVED');
  });

  it('sin conexión durante el refresh NO cierra la sesión', () => {
    http.get(`${API}/a`).subscribe({ error: () => undefined });
    ctrl.expectOne(`${API}/a`).flush({ code: 'SESSION_EXPIRED', message: 'x' }, { status: 401, statusText: '' });
    ctrl.expectOne(`${API}/auth/refresh`).error(new ProgressEvent('error'));

    expect(tokens.refresh()).toBe('refresh-1');
    expect(currentUser.isLoggedIn()).toBe(true);
  });

  it('los errores que no son 401 pasan sin tocar la sesión', () => {
    let status = 0;
    http.get(`${API}/roles/9`).subscribe({ error: (e) => (status = e.status) });
    ctrl.expectOne(`${API}/roles/9`).flush({ code: 'FORBIDDEN', message: 'x' }, { status: 403, statusText: '' });

    expect(status).toBe(403);
    expect(tokens.refresh()).toBe('refresh-1');
  });

  it('logout revoca en la API y limpia aunque la API falle', () => {
    auth.logout();
    expect(tokens.refresh()).toBeNull();
    expect(currentUser.isLoggedIn()).toBe(false);
    const req = ctrl.expectOne(`${API}/auth/logout`);
    expect(req.request.body).toEqual({ refreshToken: 'refresh-1' });
    req.flush({ message: 'error' }, { status: 500, statusText: '' });
  });
});
