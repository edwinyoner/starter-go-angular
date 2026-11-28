import { inject } from '@angular/core';
import { CanActivateFn, Route, Router } from '@angular/router';

import { AuthService } from './auth.service';
import { CurrentUserService } from './current-user.service';

/**
 * Rutas del panel: piden sesión. Sin sesión, al login recordando a dónde iba
 * (y con el motivo, si la sesión terminó al abrir el panel).
 */
export const authGuard: CanActivateFn = (_route, state) => {
  if (inject(CurrentUserService).isLoggedIn()) return true;
  const reason = inject(AuthService).takePendingReason();
  return inject(Router).createUrlTree(['/login'], {
    queryParams: { returnUrl: state.url === '/' ? null : state.url, reason },
  });
};

/** Solo el login: con sesión no tiene sentido verlo. */
export const guestGuard: CanActivateFn = () =>
  inject(CurrentUserService).isLoggedIn() ? inject(Router).createUrlTree(['/dashboard']) : true;

/**
 * Protege una vista por PERMISO, nunca por nombre de rol. Lee los permisos de
 * route.data.permissions. Ocultar el botón no basta: alguien puede escribir
 * la URL a mano.
 */
export const permissionGuard: CanActivateFn = (route) => {
  const required = (route.data['permissions'] as string[] | undefined) ?? [];
  return inject(CurrentUserService).has(...required) ? true : inject(Router).createUrlTree(['/forbidden']);
};

/**
 * Declara una ruta protegida por permisos. runGuardsAndResolvers "always"
 * permite volver a evaluar el guard cuando la sincronización detecta que el
 * usuario perdió un permiso mientras miraba la vista.
 */
export function withPermissions(route: Route, ...permissions: string[]): Route {
  return {
    ...route,
    canActivate: [...(route.canActivate ?? []), permissionGuard],
    runGuardsAndResolvers: 'always',
    data: { ...route.data, permissions },
  };
}
