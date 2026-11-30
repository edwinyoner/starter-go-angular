import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { CdkMenu, CdkMenuGroup, CdkMenuItemRadio, CdkMenuTrigger } from '@angular/cdk/menu';
import { Router } from '@angular/router';

import { AuthService } from '../../core/auth/auth.service';
import { UserRole } from '../../core/auth/auth.models';
import { CurrentUserService } from '../../core/auth/current-user.service';
import { toApiError } from '../../core/http/api-error';
import { ToastService } from '../../shared/ui/toast';

/**
 * Perfil (rol activo) en la barra superior, a la derecha del botón de tema.
 *
 *   - Con un solo rol: solo se muestra, no hay nada que elegir.
 *   - Con dos o más: despliega sus roles y cambia el activo sin cerrar sesión.
 *
 * Se llama "Perfil", como en el login, para que el usuario no vea dos nombres
 * para lo mismo. Al cambiar se va al Dashboard: la vista en la que estaba
 * puede no estar permitida para el rol nuevo.
 */
@Component({
  selector: 'app-role-switcher',
  imports: [CdkMenuTrigger, CdkMenu, CdkMenuGroup, CdkMenuItemRadio],
  template: `
    @if (roles().length > 1) {
      <button
        type="button"
        class="chip chip-button"
        [cdkMenuTriggerFor]="menu"
        [disabled]="busy()"
        [attr.aria-label]="'Perfil: ' + active() + '. Cambiar de perfil'"
        title="Cambiar de perfil"
      >
        @if (busy()) {
          <span class="spinner" aria-hidden="true"></span>
        } @else {
          <i class="fa-solid fa-shield-halved" aria-hidden="true"></i>
        }
        <span class="chip-name">{{ active() }}</span>
        <i class="fa-solid fa-chevron-down chevron" aria-hidden="true"></i>
      </button>
      <ng-template #menu>
        <div class="menu roles-menu" cdkMenu>
          <div class="menu-title" role="presentation">Cambiar de perfil</div>
          <div cdkMenuGroup>
            @for (r of roles(); track r.id) {
              @let current = r.name === active();
              <button
                type="button"
                class="menu-item role-item"
                cdkMenuItemRadio
                [cdkMenuItemChecked]="current"
                [cdkMenuItemDisabled]="current || !r.active"
                [disabled]="current || !r.active"
                [class.current]="current"
                (cdkMenuItemTriggered)="choose(r)"
              >
                <i [class]="current ? 'fa-solid fa-circle-check check' : 'fa-regular fa-circle'" aria-hidden="true"></i>
                <span class="role-text">
                  <span class="role-name">{{ r.name }}</span>
                  @if (r.description) {
                    <span class="role-desc">{{ r.description }}</span>
                  }
                </span>
                @if (current) {
                  <span class="badge badge-primary">En uso</span>
                } @else if (!r.active) {
                  <span class="badge">Desactivado</span>
                }
              </button>
            }
          </div>
        </div>
      </ng-template>
    } @else if (active()) {
      <span class="chip" title="Tu perfil">
        <i class="fa-solid fa-shield-halved" aria-hidden="true"></i>
        <span class="chip-name">{{ active() }}</span>
      </span>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
    }
    /* Píldora con el color de las insignias de rol. */
    .chip {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      max-width: 220px;
      height: 32px;
      padding: 0 var(--space-3);
      font: inherit;
      font-size: var(--text-sm);
      font-weight: 600;
      color: var(--badge-role-text);
      background: var(--badge-role-bg);
      border: 1px solid transparent;
      border-radius: var(--radius-full);
      white-space: nowrap;
    }
    .chip-button {
      cursor: pointer;
    }
    .chip-button:hover:not(:disabled) {
      border-color: currentColor;
    }
    .chip-button:disabled {
      cursor: progress;
      opacity: 0.7;
    }
    .chip-name {
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .chevron {
      font-size: 0.65rem;
    }
    .spinner {
      width: 14px;
      height: 14px;
    }
    /* Celular: solo el ícono (el nombre queda en el aria-label). */
    @media (max-width: 575px) {
      .chip-name {
        display: none;
      }
      .chip {
        padding: 0 var(--space-2);
      }
    }

    .roles-menu {
      width: 280px;
      max-width: calc(100vw - 2 * var(--space-4));
    }
    .menu-title {
      padding: var(--space-2) var(--space-3) var(--space-1);
      font-size: var(--text-xs);
      font-weight: 700;
      letter-spacing: 0.06em;
      text-transform: uppercase;
      color: var(--text-muted);
    }
    .role-item {
      gap: var(--space-3);
    }
    .role-item:disabled {
      cursor: default;
    }
    .role-item:disabled:not(.current) {
      opacity: 0.55;
    }
    .role-item.current {
      background: var(--surface-2);
    }
    .check {
      color: var(--success);
    }
    .role-text {
      flex: 1;
      display: flex;
      flex-direction: column;
      min-width: 0;
    }
    .role-name {
      font-weight: 600;
    }
    .role-desc {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      font-size: var(--text-xs);
      color: var(--text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoleSwitcher {
  private readonly auth = inject(AuthService);
  private readonly currentUser = inject(CurrentUserService);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);

  protected readonly active = this.currentUser.activeRole;
  protected readonly roles = computed(() => this.currentUser.user()?.roles ?? []);
  protected readonly busy = signal(false);

  protected choose(role: UserRole): void {
    if (this.busy() || role.name === this.active() || !role.active) return;
    this.busy.set(true);
    this.auth.switchRole(role.id).subscribe({
      next: (u) => {
        this.busy.set(false);
        void this.router.navigateByUrl('/dashboard');
        this.toast.success(`Ahora estás con el perfil ${u.activeRole}.`);
      },
      error: (err: unknown) => {
        this.busy.set(false);
        const e = toApiError(err);
        if (e.status === 401) return; // la sesión terminó: el interceptor ya llevó al login
        if (e.code === 'ROLE_NOT_ASSIGNED') {
          this.toast.error(`Ya no tienes el perfil ${role.name} o está desactivado.`);
          // La lista de roles estaba vieja: se recarga para que el menú la refleje.
          this.auth.loadMe().subscribe({ error: () => undefined });
          return;
        }
        this.toast.error(e.message);
      },
    });
  }
}
