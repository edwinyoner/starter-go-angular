import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';

import { CurrentUser } from '../../../core/auth/auth.models';

interface Step {
  label: string;
  done: boolean;
  /** Qué hacer si falta (texto o enlace a Editar perfil). */
  hint: string;
  link: boolean;
}

/**
 * "Tu perfil al x %": anillo de avance y lista de lo que falta, con enlace a
 * Editar perfil para lo que el propio usuario puede completar. El correo lo
 * verifica él desde su bandeja (no hay botón aquí).
 */
@Component({
  selector: 'app-profile-progress',
  imports: [RouterLink],
  template: `
    <div class="top">
      <div class="ring" [style.--pct]="pct()" role="img" [attr.aria-label]="'Perfil completo al ' + pct() + ' %'">
        <span class="ring-value">{{ pct() }}<small>%</small></span>
      </div>
      <div>
        <strong>{{ pct() === 100 ? 'Perfil completo' : 'Completa tu perfil' }}</strong>
        <span class="text-muted">
          {{ pct() === 100 ? 'Tienes todo al día.' : 'Te faltan ' + missing() + ' de ' + steps().length + ' pasos.' }}
        </span>
      </div>
    </div>
    <ul class="steps">
      @for (s of steps(); track s.label) {
        <li [class.done]="s.done">
          <span class="check"><i class="fa-solid" [class]="s.done ? 'fa-check' : 'fa-circle-exclamation'" aria-hidden="true"></i></span>
          <span class="step-text">
            {{ s.label }}
            @if (!s.done) {
              <small class="text-muted">{{ s.hint }}</small>
            }
          </span>
          @if (!s.done && s.link) {
            <a class="btn btn-sm" routerLink="/profile/edit">Agregar</a>
          }
        </li>
      }
    </ul>
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-4); }
    .top { display: flex; align-items: center; gap: var(--space-4); }
    .top > div:last-child { display: flex; flex-direction: column; font-size: var(--text-sm); }
    .ring {
      flex: none; display: grid; place-items: center; width: 76px; height: 76px; border-radius: 50%;
      background: conic-gradient(var(--success) calc(var(--pct) * 1%), var(--surface-2) 0);
    }
    .ring-value {
      display: flex; align-items: baseline; justify-content: center; line-height: 60px; width: 60px; height: 60px; border-radius: 50%;
      font-size: var(--text-lg); font-weight: 700; background: var(--surface);
    }
    .ring-value small { font-size: var(--text-xs); font-weight: 400; }
    .steps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--space-2); }
    .steps li {
      display: flex; align-items: center; gap: var(--space-3); padding: var(--space-2) var(--space-3);
      border: 1px solid var(--border); border-radius: var(--radius); font-size: var(--text-sm);
    }
    .check {
      flex: none; display: grid; place-items: center; width: 26px; height: 26px; border-radius: 50%;
      font-size: 0.75rem; color: var(--warning); background: var(--warning-soft);
    }
    .done .check { color: var(--success); background: color-mix(in srgb, var(--success) 15%, transparent); }
    .step-text { flex: 1; display: flex; flex-direction: column; }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfileProgress {
  readonly user = input.required<CurrentUser>();

  protected readonly steps = computed<Step[]>(() => {
    const u = this.user();
    return [
      { label: 'Nombres y apellidos', done: !!u.firstName && !!u.lastName, hint: 'Agrégalos en Editar perfil.', link: true },
      { label: 'Correo verificado', done: u.emailVerified, hint: 'Abre el enlace que te enviamos.', link: false },
      { label: 'Foto de perfil', done: !!u.profilePicture, hint: 'Para que te reconozcan.', link: true },
      { label: 'Celular', done: !!u.phoneNumber, hint: 'Opcional.', link: true },
    ];
  });
  protected readonly missing = computed(() => this.steps().filter((s) => !s.done).length);
  protected readonly pct = computed(() => {
    const s = this.steps();
    return Math.round(((s.length - this.missing()) / s.length) * 100);
  });
}
