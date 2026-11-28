import { DOCUMENT, Injectable, computed, effect, inject, signal } from '@angular/core';

export type ThemeMode = 'light' | 'dark' | 'system';

const STORAGE_KEY = 'theme';

/**
 * Tema claro, oscuro o "según el sistema".
 *
 * Cómo funciona:
 *   1. La preferencia se guarda en localStorage para recordarla.
 *   2. El tema efectivo se escribe en <html data-theme="...">; el CSS solo
 *      cambia los valores de las variables (src/styles/tokens.css).
 *   3. En modo "system" se escucha el cambio del sistema operativo en vivo.
 *
 * index.html aplica el tema guardado ANTES de que cargue Angular, para que
 * la página no destelle en blanco al abrirla en modo oscuro.
 */
@Injectable({ providedIn: 'root' })
export class ThemeService {
  private readonly document = inject(DOCUMENT);
  // matchMedia falta en algunos entornos (pruebas con jsdom, navegadores
  // incrustados): sin él, "según el sistema" se comporta como claro.
  private readonly media =
    typeof this.document.defaultView?.matchMedia === 'function'
      ? this.document.defaultView.matchMedia('(prefers-color-scheme: dark)')
      : undefined;
  private readonly systemDark = signal(this.media?.matches ?? false);

  readonly mode = signal<ThemeMode>(readStoredMode());
  readonly effective = computed<'light' | 'dark'>(() =>
    this.mode() === 'system' ? (this.systemDark() ? 'dark' : 'light') : (this.mode() as 'light' | 'dark'),
  );

  constructor() {
    this.media?.addEventListener('change', (e) => this.systemDark.set(e.matches));
    effect(() => {
      this.document.documentElement.dataset['theme'] = this.effective();
      localStorage.setItem(STORAGE_KEY, this.mode());
    });
  }

  set(mode: ThemeMode): void {
    this.mode.set(mode);
  }
}

function readStoredMode(): ThemeMode {
  const v = localStorage.getItem(STORAGE_KEY);
  return v === 'light' || v === 'dark' || v === 'system' ? v : 'system';
}
