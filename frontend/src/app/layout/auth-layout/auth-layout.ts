import { ChangeDetectionStrategy, Component, computed, inject, input, linkedSignal } from '@angular/core';

import { APP_VERSION } from '../../core/config/app-version';
import { BrandService } from '../../core/config/brand.service';

/**
 * Marco de las pantallas sin sesión (login, recuperar contraseña, verificar
 * correo): tarjeta centrada con la marca. Cada vista pone su contenido dentro.
 */
@Component({
  selector: 'app-auth-layout',
  template: `
    <main class="auth">
      <div class="auth-card card">
        @let b = brand.brand();
        @let name = b.systemName.trim();
        @let logo = logoSrc();
        <!-- Cabecera de la marca (decisión del proyecto): solo el logo; sin logo
             (o si no carga), solo el nombre del sistema; sin ninguno, no hay cabecera.
             El pie lleva el nombre comercial: los derechos son de la empresa. -->
        @if (logo || name) {
          <div class="auth-brand">
            @if (logo) {
              <img class="auth-logo" [src]="logo" [alt]="name" (error)="logoAttempt.set(logoAttempt() + 1)" />
            } @else {
              <div class="auth-name">{{ name }}</div>
            }
          </div>
        }
        <div class="card-body">
          <!-- Encabezado centrado; el formulario de debajo queda alineado a la izquierda. -->
          <header class="auth-head">
            <h1 class="auth-title">{{ heading() }}</h1>
            @if (subtitle()) {
              <p class="text-muted">{{ subtitle() }}</p>
            }
          </header>
          <ng-content />
        </div>
      </div>
      <p class="auth-footer">
        &copy; {{ year }}@if (brand.brand().name.trim(); as n) { {{ n }}} &middot; v{{ version }}
      </p>
    </main>
  `,
  styles: `
    .auth {
      min-height: 100vh;
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      padding: var(--space-5) var(--space-4);
      background:
        radial-gradient(circle at 15% 10%, color-mix(in srgb, var(--brand-500) 18%, transparent), transparent 45%),
        var(--bg);
    }
    .auth-card {
      width: min(420px, 100%);
      overflow: hidden;
    }
    .auth-brand {
      display: flex;
      align-items: center;
      justify-content: center; /* marca centrada, igual que el título */
      gap: var(--space-3);
      /* Alto fijo (decisión del proyecto): el logo se adapta a él, no al revés.
         14 px arriba y abajo para que no quede pegado a los bordes. */
      box-sizing: border-box;
      height: 117px;
      padding: 14px var(--space-5);
      /* Sin franja de color (decisión del proyecto): mismo fondo que la tarjeta y
         una línea fina que la separa del formulario. */
      border-bottom: 1px solid var(--border);
      color: var(--text);
    }
    /* El logo llena el alto disponible sin deformarse; si es muy ancho, lo
       limita el ancho de la tarjeta. La API ya le recortó el margen vacío al
       subirlo (copia logoTrimmedUrl), así que lo que se ve es el logo entero. */
    .auth-logo {
      height: 100%;
      width: auto;
      max-width: 100%;
      object-fit: contain;
    }
    /* Solo el nombre: grande y en hasta dos líneas dentro del alto fijo. */
    .auth-name {
      font-size: var(--text-xl);
      font-weight: 700;
      line-height: 1.25;
      letter-spacing: 0.06em;
      text-align: center;
      text-transform: uppercase;
      display: -webkit-box;
      -webkit-line-clamp: 2;
      -webkit-box-orient: vertical;
      overflow: hidden;
    }
    .auth-head {
      text-align: center;
    }
    .auth-title {
      font-size: var(--text-xl);
      margin-bottom: var(--space-2);
    }
    .auth-footer {
      margin-top: var(--space-4);
      font-size: var(--text-xs);
      color: var(--text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AuthLayout {
  /**
   * Título visible. Se llama heading y no title a propósito: un atributo
   * title en el elemento haría que el navegador muestre ese texto como
   * tooltip al pasar el mouse por todo el componente.
   */
  readonly heading = input.required<string>();
  readonly subtitle = input('');
  protected readonly brand = inject(BrandService);
  /**
   * Logos a probar, en orden: la copia recortada (solo aquí, grande en la
   * cabecera) y el original (un logo subido antes de existir la copia no la
   * tiene). Si ninguno carga, se muestra el nombre.
   */
  private readonly logoCandidates = computed(() => {
    const b = this.brand.brand();
    return [b.logoTrimmedUrl, b.logoUrl].filter((u): u is string => !!u);
  });
  /** Cuántos fallaron; vuelve a 0 si cambia la marca. */
  protected readonly logoAttempt = linkedSignal({ source: this.logoCandidates, computation: () => 0 });
  protected readonly logoSrc = computed(() => this.logoCandidates()[this.logoAttempt()] ?? null);
  protected readonly year = new Date().getFullYear();
  protected readonly version = APP_VERSION;
}
