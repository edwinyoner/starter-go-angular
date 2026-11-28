import { ChangeDetectionStrategy, Component, DestroyRef, effect, inject, signal } from '@angular/core';
import { RouterOutlet } from '@angular/router';

import { AuthService } from '../../core/auth/auth.service';
import { IdleWatch } from '../../core/auth/idle-watch.service';
import { SessionSync } from '../../core/auth/session-sync.service';
import { APP_VERSION } from '../../core/config/app-version';
import { BrandService } from '../../core/config/brand.service';
import { Toasts } from '../../shared/ui/toast';
import { Header } from '../header/header';
import { Sidebar } from '../sidebar/sidebar';

const COLLAPSED_KEY = 'sidebar-collapsed';

/**
 * Estructura del panel: menú lateral, barra superior y contenido.
 *
 *   - Escritorio: el menú se puede minimizar y la preferencia se recuerda en
 *     localStorage (como el panel de referencia).
 *   - Celular: el menú se oculta y se abre encima del contenido; se cierra al
 *     elegir una opción, al tocar fuera o con Esc.
 *
 * Mientras el Shell está abierto corre la sincronización de sesión.
 */
@Component({
  selector: 'app-shell',
  imports: [RouterOutlet, Sidebar, Header, Toasts],
  templateUrl: './shell.html',
  styleUrl: './shell.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:keydown.escape)': 'closeMobile()' },
})
export class Shell {
  private readonly auth = inject(AuthService);
  protected readonly brand = inject(BrandService);
  protected readonly year = new Date().getFullYear();
  protected readonly version = APP_VERSION;
  protected readonly collapsed = signal(localStorage.getItem(COLLAPSED_KEY) === 'true');
  protected readonly mobileOpen = signal(false);

  constructor() {
    effect(() => localStorage.setItem(COLLAPSED_KEY, String(this.collapsed())));
    inject(SessionSync).start(inject(DestroyRef));
    inject(IdleWatch).start(inject(DestroyRef));
  }

  protected toggleCollapsed(): void {
    this.collapsed.update((v) => !v);
  }

  protected openMobile(): void {
    this.mobileOpen.set(true);
  }

  protected closeMobile(): void {
    this.mobileOpen.set(false);
  }

  protected logout(): void {
    this.auth.logout();
  }
}
