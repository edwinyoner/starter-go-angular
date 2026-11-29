import { HttpErrorResponse, HttpInterceptorFn, HttpRequest } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, switchMap, throwError } from 'rxjs';

import { environment } from '../../../environments/environment';
import { AuthService } from './auth.service';
import { isSessionEndReason } from './session-end';
import { TokenStorage } from './token-storage';

/**
 * Rutas públicas de la API: no llevan token ni disparan el refresh.
 * (/auth/profile y /auth/change-password NO están aquí: piden sesión.)
 */
const PUBLIC_PATHS = new Set([
  '/auth/login',
  '/auth/login-roles',
  '/auth/captcha',
  '/company/public',
  '/auth/refresh',
  '/auth/logout',
  '/auth/verify-email',
  '/auth/resend-verification',
  '/auth/forgot-password',
  '/auth/reset-password',
]);

/**
 * Agrega el token a cada petición a la API y maneja el 401:
 *
 *   - code SESSION_EXPIRED (o sin code): el access token venció. Se renueva
 *     con el refresh y se repite la petición UNA vez.
 *   - cualquier otro motivo (PASSWORD_CHANGED, ACCOUNT_DISABLED, ...): la
 *     sesión terminó de verdad; renovar no serviría. Se cierra con ese motivo.
 */
export const authInterceptor: HttpInterceptorFn = (req, next) => {
  if (!req.url.startsWith(environment.apiUrl)) return next(req);
  const path = req.url.slice(environment.apiUrl.length).split('?')[0];
  if (PUBLIC_PATHS.has(path)) return next(req);

  const tokens = inject(TokenStorage);
  const auth = inject(AuthService);
  const sent = tokens.access();

  return next(withToken(req, sent)).pipe(
    catchError((err: unknown) => {
      if (!(err instanceof HttpErrorResponse) || err.status !== 401) return throwError(() => err);

      const code = (err.error as { code?: unknown } | null)?.code;
      if (isSessionEndReason(code) && code !== 'SESSION_EXPIRED') {
        auth.endSession(code);
        return throwError(() => err);
      }

      // Si otra petición ya renovó el token mientras esta viajaba, basta con
      // reintentar con el nuevo: renovar otra vez gastaría un refresh.
      const current = tokens.access();
      if (current && current !== sent) return next(withToken(req, current));

      return auth.refresh().pipe(switchMap((fresh) => next(withToken(req, fresh))));
    }),
  );
};

function withToken(req: HttpRequest<unknown>, token: string | null): HttpRequest<unknown> {
  return token ? req.clone({ setHeaders: { Authorization: `Bearer ${token}` } }) : req;
}
