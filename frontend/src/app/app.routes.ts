import { Routes } from '@angular/router';

import { environment } from '../environments/environment';
import { authGuard, guestGuard } from './core/auth/guards';
import { Shell } from './layout/shell/shell';

/**
 * Rutas. Las vistas se cargan bajo demanda (loadComponent): el navegador
 * descarga el código de cada pantalla solo cuando alguien entra ahí.
 *
 *   - Públicas: login (solo sin sesión), recuperar contraseña y verificar
 *     correo (estas dos sin guard: el enlace del correo debe abrir siempre).
 *   - Panel: todo lo que va dentro del Shell pide sesión (authGuard). Las
 *     vistas con permiso usan withPermissions(...) de core/auth/guards.ts
 *     (fase 5c: usuarios, roles, permisos).
 */
export const routes: Routes = [
  {
    path: 'login',
    title: 'Iniciar sesión',
    canActivate: [guestGuard],
    loadComponent: () => import('./views/auth/login/login').then((m) => m.Login),
  },
  {
    path: 'forgot-password',
    title: 'Recuperar contraseña',
    loadComponent: () => import('./views/auth/forgot-password/forgot-password').then((m) => m.ForgotPassword),
  },
  {
    path: 'reset-password',
    title: 'Nueva contraseña',
    loadComponent: () => import('./views/auth/reset-password/reset-password').then((m) => m.ResetPassword),
  },
  {
    path: 'verify-email',
    title: 'Verificación de correo',
    loadComponent: () => import('./views/auth/verify-email/verify-email').then((m) => m.VerifyEmail),
  },
  {
    path: '',
    component: Shell,
    canActivate: [authGuard],
    canActivateChild: [authGuard],
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'dashboard' },
      {
        path: 'dashboard',
        title: 'Dashboard',
        loadComponent: () => import('./views/dashboard/dashboard').then((m) => m.Dashboard),
      },
      {
        path: 'forbidden',
        title: 'Sin permiso',
        loadComponent: () => import('./views/forbidden/forbidden').then((m) => m.Forbidden),
      },
      ...(environment.production
        ? []
        : [
            {
              path: 'design-system',
              title: 'Guía de estilos',
              loadComponent: () => import('./views/design-system/design-system').then((m) => m.DesignSystem),
            },
          ]),
      {
        path: '**',
        title: 'Página no encontrada',
        loadComponent: () => import('./views/not-found/not-found').then((m) => m.NotFound),
      },
    ],
  },
];
