import { Routes } from '@angular/router';

import { environment } from '../environments/environment';
import { Shell } from './layout/shell/shell';

/**
 * Rutas. Las vistas se cargan bajo demanda (loadComponent): el navegador
 * descarga el código de "Usuarios" solo cuando alguien entra ahí.
 * Las vistas de la fase 5c (usuarios, roles, permisos, perfil) y el login
 * (fase 5b, fuera del Shell) se agregan aquí.
 */
export const routes: Routes = [
  {
    path: '',
    component: Shell,
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'dashboard' },
      {
        path: 'dashboard',
        title: 'Dashboard',
        loadComponent: () => import('./views/dashboard/dashboard').then((m) => m.Dashboard),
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
