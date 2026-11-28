import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { User } from '../users.models';

interface Check {
  label: string;
  ok: boolean;
  /** Qué significa o cómo se resuelve. */
  help: string;
}

/**
 * "¿Puede entrar al panel?": las mismas condiciones que revisa el login de la
 * API (correo verificado, cuenta activa y al menos un rol), con el veredicto
 * arriba y, en cada condición que falla, cómo resolverla (desde Editar).
 */
@Component({
  selector: 'app-user-access',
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
      @for (c of checks(); track $index) {
        <li [class.ok]="c.ok">
          <i class="fa-solid" [class]="c.ok ? 'fa-circle-check' : 'fa-circle-xmark'" aria-hidden="true"></i>
          <div class="check-text">
            <span>{{ c.label }}</span>
            <span class="text-muted">{{ c.help }}</span>
          </div>
        </li>
      }
    </ul>
  `,
  styleUrl: './user-access.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserAccess {
  readonly user = input.required<User>();

  protected readonly checks = computed<Check[]>(() => {
    const u = this.user();
    return [
      {
        // El título dice el estado real: con check lo que cumple, con cruz lo que falta.
        label: u.emailVerified ? 'Correo verificado' : 'Correo sin verificar',
        ok: u.emailVerified,
        help: u.emailVerified ? u.email : 'Reenvíale sus credenciales desde Editar: incluyen el enlace de verificación.',
      },
      {
        label: u.status ? 'Cuenta activa' : u.emailVerified ? 'Cuenta desactivada' : 'Cuenta inactiva',
        ok: u.status,
        // Sin verificar se activa sola al verificar; verificada e inactiva = la desactivó un administrador.
        help: u.status
          ? 'Habilitada para entrar.'
          : u.emailVerified
            ? 'Un administrador la desactivó. Actívala desde Editar.'
            : 'Se activará sola cuando verifique su correo.',
      },
      {
        label: u.roles.length ? 'Rol asignado' : 'Sin rol asignado',
        ok: u.roles.length > 0,
        help: u.roles.length ? `Entra como ${u.roles.map((r) => r.name).join(' o ')}.` : 'Asígnale al menos un rol desde Editar.',
      },
    ];
  });
  protected readonly canLogin = computed(() => this.checks().every((c) => c.ok));
}
