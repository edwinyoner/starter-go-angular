import { ChangeDetectionStrategy, Component, effect, signal } from '@angular/core';
import { RouterOutlet } from '@angular/router';

import { BRAND } from '../../core/config/brand';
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
 */
@Component({
  selector: 'app-shell',
  imports: [RouterOutlet, Sidebar, Header],
  templateUrl: './shell.html',
  styleUrl: './shell.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:keydown.escape)': 'closeMobile()' },
})
export class Shell {
  protected readonly brand = BRAND;
  protected readonly year = new Date().getFullYear();
  protected readonly collapsed = signal(localStorage.getItem(COLLAPSED_KEY) === 'true');
  protected readonly mobileOpen = signal(false);

  constructor() {
    effect(() => localStorage.setItem(COLLAPSED_KEY, String(this.collapsed())));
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

  /** Se conecta con la autenticación en la fase 5b. */
  protected logout(): void {}
}
