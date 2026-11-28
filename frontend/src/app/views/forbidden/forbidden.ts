import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';

/** Destino del permissionGuard: la vista existe, pero el rol activo no tiene permiso. */
@Component({
  selector: 'app-forbidden',
  imports: [RouterLink],
  template: `
    <div class="card card-body forbidden">
      <i class="fa-solid fa-lock icon" aria-hidden="true"></i>
      <h1>Sin permiso</h1>
      <p class="text-muted">Tu rol activo no tiene acceso a esta sección. Si crees que es un error, comunícate con el administrador.</p>
      <a class="btn btn-primary" routerLink="/dashboard">Volver al inicio</a>
    </div>
  `,
  styles: `
    .forbidden {
      max-width: 480px;
      margin: var(--space-6) auto;
      text-align: center;
    }
    .icon {
      font-size: 2.5rem;
      color: var(--warning);
      margin-bottom: var(--space-3);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Forbidden {}
