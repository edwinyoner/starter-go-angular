import { Routes } from '@angular/router';

import { environment } from '../environments/environment';
import { authGuard, guestGuard, withPermissions } from './core/auth/auth.guards';

/**
 * Rutas. Las vistas se cargan bajo demanda (loadComponent): el navegador
 * descarga el código de cada pantalla solo cuando alguien entra ahí.
 *
 *   - Públicas: login (solo sin sesión), recuperar contraseña y verificar
 *     correo (estas dos sin guard: el enlace del correo debe abrir siempre).
 *   - Panel: todo lo que va dentro del Shell pide sesión (authGuard). Las
 *     vistas con permiso usan withPermissions(ruta, ...permisos).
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
    // El Shell (menú, barra, diálogos) también se carga bajo demanda: el login
    // no lo necesita y así la primera carga es más liviana.
    loadComponent: () => import('./layout/shell/shell').then((m) => m.Shell),
    canActivate: [authGuard],
    canActivateChild: [authGuard],
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'dashboard' },
      {
        path: 'dashboard',
        title: 'Dashboard',
        loadComponent: () => import('./views/dashboard/dashboard').then((m) => m.Dashboard),
      },
      withPermissions(
        {
          path: 'users',
          title: 'Usuarios',
          loadComponent: () => import('./views/users/user-index/user-index').then((m) => m.UserIndex),
        },
        'users.read',
      ),
      withPermissions(
        {
          path: 'users/new',
          title: 'Nuevo usuario',
          loadComponent: () => import('./views/users/user-create/user-create').then((m) => m.UserCreate),
        },
        'users.create',
      ),
      withPermissions(
        {
          path: 'users/:id',
          title: 'Usuario',
          loadComponent: () => import('./views/users/user-show/user-show').then((m) => m.UserShow),
        },
        'users.read',
      ),
      withPermissions(
        {
          path: 'users/:id/edit',
          title: 'Editar usuario',
          loadComponent: () => import('./views/users/user-edit/user-edit').then((m) => m.UserEdit),
        },
        'users.update',
      ),
      withPermissions(
        {
          path: 'roles',
          title: 'Roles',
          loadComponent: () => import('./views/roles/role-index/role-index').then((m) => m.RoleIndex),
        },
        'roles.read',
      ),
      // Crear y editar roles necesita además el catálogo de permisos.
      withPermissions(
        {
          path: 'roles/new',
          title: 'Nuevo rol',
          loadComponent: () => import('./views/roles/role-create/role-create').then((m) => m.RoleCreate),
        },
        'roles.create',
        'permissions.read',
      ),
      withPermissions(
        {
          path: 'roles/:id',
          title: 'Rol',
          loadComponent: () => import('./views/roles/role-show/role-show').then((m) => m.RoleShow),
        },
        'roles.read',
      ),
      withPermissions(
        {
          path: 'roles/:id/edit',
          title: 'Editar rol',
          loadComponent: () => import('./views/roles/role-edit/role-edit').then((m) => m.RoleEdit),
        },
        'roles.update',
        'permissions.read',
      ),
      withPermissions(
        {
          path: 'permissions',
          title: 'Permisos',
          loadComponent: () =>
            import('./views/permissions/permission-index/permission-index').then((m) => m.PermissionIndex),
        },
        'permissions.read',
      ),
      withPermissions(
        {
          path: 'audit',
          title: 'Auditoría',
          loadComponent: () => import('./views/audit/audit-index/audit-index').then((m) => m.AuditIndex),
        },
        'audit.read',
      ),
      // Empresa: registro único, solo ver (show) y editar (edit).
      withPermissions(
        {
          path: 'company',
          title: 'Empresa',
          loadComponent: () => import('./views/company/company-show/company-show').then((m) => m.CompanyShow),
        },
        'company.read',
      ),
      withPermissions(
        {
          path: 'company/edit',
          title: 'Editar empresa',
          loadComponent: () => import('./views/company/company-edit/company-edit').then((m) => m.CompanyEdit),
        },
        'company.update',
      ),
      // Mi perfil: solo pide sesión (cada uno se edita a sí mismo). Ver,
      // editar y cambiar la contraseña son pantallas separadas.
      {
        path: 'profile',
        title: 'Mi perfil',
        loadComponent: () => import('./views/profile/profile-show/profile-show').then((m) => m.ProfileShow),
      },
      {
        path: 'profile/edit',
        title: 'Editar mi perfil',
        loadComponent: () => import('./views/profile/profile-edit/profile-edit').then((m) => m.ProfileEdit),
      },
      {
        path: 'profile/password',
        title: 'Cambiar contraseña',
        loadComponent: () => import('./views/profile/profile-password/profile-password').then((m) => m.ProfilePassword),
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
