import { ChangeDetectionStrategy, Component, computed, inject, output } from '@angular/core';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { RouterLink } from '@angular/router';

import { CurrentUserService } from '../../core/auth/current-user.service';
import { ThemeMode, ThemeService } from '../../core/theme/theme.service';
import { Avatar } from '../../shared/ui/avatar';
import { RoleSwitcher } from './role-switcher';

@Component({
  selector: 'app-header',
  imports: [CdkMenuTrigger, CdkMenu, CdkMenuItem, RouterLink, Avatar, RoleSwitcher],
  templateUrl: './header.html',
  styleUrl: './header.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Header {
  private readonly theme = inject(ThemeService);
  private readonly currentUser = inject(CurrentUserService);

  /** Abre el menú lateral en celular. */
  readonly openMenu = output<void>();
  /** Cerrar sesión (lo maneja el contenedor, que conoce la autenticación). */
  readonly logout = output<void>();

  protected readonly user = this.currentUser.user;
  protected readonly fullName = this.currentUser.fullName;
  protected readonly activeRole = this.currentUser.activeRole;
  protected readonly mode = this.theme.mode;

  protected readonly themes: { mode: ThemeMode; label: string; icon: string }[] = [
    { mode: 'light', label: 'Claro', icon: 'fa-solid fa-sun' },
    { mode: 'dark', label: 'Oscuro', icon: 'fa-solid fa-moon' },
    { mode: 'system', label: 'Según el sistema', icon: 'fa-solid fa-desktop' },
  ];

  /** Opción elegida: su ícono va en la barra. */
  protected readonly current = computed(() => this.themes.find((t) => t.mode === this.mode()) ?? this.themes[2]);

  /** Modo que viene con el próximo clic (en el orden de `themes`, en círculo). */
  protected readonly next = computed(() => this.themes[(this.themes.indexOf(this.current()) + 1) % this.themes.length]);

  protected cycleTheme(): void {
    this.theme.set(this.next().mode);
  }
}
