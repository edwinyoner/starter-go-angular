import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';

import { User } from '../users.models';

interface Check {
  label: string;
  ok: boolean;
  /** Qué significa o cómo se resuelve. */
  help: string;
  /** Botón para resolverlo aquí mismo (si se tiene permiso). */
  fix?: 'credentials' | 'edit';
}

/**
 * "¿Puede entrar al panel?": las mismas condiciones que revisa el login de la
 * API (correo verificado, cuenta activa y al menos un rol), con el veredicto
 * arriba y, en cada condición que falla, el botón para resolverla.
 */
@Component({
  selector: 'app-user-access',
  imports: [RouterLink],
  template: `
    @let ok = canLogin();
    <div class="verdict" [class.ok]="ok">
      <span class="verdict-icon"><i class="fa-solid" [class]="ok ? 'fa-door-open' : 'fa-door-closed'" aria-hidden="true"></i></span>
      <div>
        <strong>{{ ok ? 'Puede iniciar sesión' : 'Todavía no puede iniciar sesión' }}</strong>
        <span class="text-muted">{{ ok ? 'Cumple todo lo que el sistema pide para entrar.' : 'Resuelve lo marcado abajo para darle acceso.' }}</span>
      </div>
    </div>

    <ul class="checks">
      @for (c of checks(); track c.label) {
        <li [class.ok]="c.ok">
          <i class="fa-solid" [class]="c.ok ? 'fa-circle-check' : 'fa-circle-xmark'" aria-hidden="true"></i>
          <div class="check-text">
            <span>{{ c.label }}</span>
            <span class="text-muted">{{ c.help }}</span>
          </div>
          @if (!c.ok && c.fix === 'credentials' && canSendCredentials()) {
            <button type="button" class="btn btn-sm btn-primary" (click)="sendCredentials.emit()">
              <i class="fa-solid fa-paper-plane" aria-hidden="true"></i> Enviar
            </button>
          } @else if (!c.ok && c.fix === 'edit' && canEdit()) {
            <a class="btn btn-sm btn-edit" [routerLink]="['/users', user().id, 'edit']"><i class="fa-solid fa-pen" aria-hidden="true"></i> Editar</a>
          }
        </li>
      }
    </ul>
  `,
  styleUrl: './user-access.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserAccess {
  readonly user = input.required<User>();
  readonly canEdit = input(false);
  readonly canSendCredentials = input(false);
  readonly sendCredentials = output<void>();

  protected readonly checks = computed<Check[]>(() => {
    const u = this.user();
    return [
      {
        label: 'Correo verificado',
        ok: u.emailVerified,
        help: u.emailVerified ? u.email : 'Envíale sus credenciales: incluyen el enlace de verificación.',
        fix: 'credentials',
      },
      {
        label: 'Cuenta activa',
        ok: u.status,
        // Sin verificar se activa sola al verificar; verificada e inactiva = la desactivó un administrador.
        help: u.status
          ? 'Habilitada para entrar.'
          : u.emailVerified
            ? 'Un administrador la desactivó. Actívala desde Editar.'
            : 'Se activará sola cuando verifique su correo.',
        fix: u.emailVerified ? 'edit' : undefined,
      },
      {
        label: 'Rol asignado',
        ok: u.roles.length > 0,
        help: u.roles.length ? `Entra como ${u.roles.map((r) => r.name).join(' o ')}.` : 'Asígnale al menos un rol.',
        fix: 'edit',
      },
    ];
  });
  protected readonly canLogin = computed(() => this.checks().every((c) => c.ok));
}
