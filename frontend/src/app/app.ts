import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';

import { CurrentUserService } from './core/auth/current-user.service';
import { ThemeService } from './core/theme/theme.service';
import { environment } from '../environments/environment';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet],
  template: '<router-outlet />',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class App {
  constructor() {
    // Crear el servicio de tema al arrancar aplica el tema guardado.
    inject(ThemeService);

    // Solo en desarrollo y solo en la fase 5a: usuario de ejemplo para ver el
    // panel completo antes de conectar el login (fase 5b lo reemplaza).
    if (!environment.production) {
      inject(CurrentUserService).set({
        id: 0,
        firstName: 'Usuario',
        lastName: 'Demo',
        email: 'demo@ejemplo.com',
        profilePicture: null,
        activeRole: 'ADMIN',
        activePermissions: ['users.read', 'roles.read', 'permissions.read'],
      });
    }
  }
}
