import { ChangeDetectionStrategy, Component, inject, input, linkedSignal } from '@angular/core';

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
        <div class="auth-brand">
          @if (b.logoUrl && !logoFailed()) {
            <img class="auth-logo" [src]="b.logoUrl" alt="" (error)="logoFailed.set(true)" />
          } @else {
            <span class="auth-initials" aria-hidden="true">{{ b.initials }}</span>
          }
          <div>
            <div class="auth-name">{{ b.name }}</div>
            <div class="auth-tagline">{{ b.tagline }}</div>
          </div>
        </div>
        <div class="card-body">
          <!-- Encabezado centrado; el formulario de debajo queda alineado a la izquierda. -->
          <header class="auth-head">
            <h1 class="auth-title">{{ title() }}</h1>
            @if (subtitle()) {
              <p class="text-muted">{{ subtitle() }}</p>
            }
          </header>
          <ng-content />
        </div>
      </div>
      <p class="auth-footer">&copy; {{ year }} {{ brand.brand().name }} &middot; v{{ version }}</p>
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
      padding: var(--space-4) var(--space-5);
      /* Sin franja de color (decisión del proyecto): mismo fondo que la tarjeta y
         una línea fina que la separa del formulario. */
      border-bottom: 1px solid var(--border);
      color: var(--text);
    }
    .auth-initials {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 40px;
      height: 40px;
      border-radius: var(--radius);
      background: var(--primary);
      color: var(--text-inverse);
      font-weight: 700;
    }
    .auth-logo {
      width: 40px;
      height: 40px;
      object-fit: contain;
      border-radius: var(--radius);
    }
    .auth-name {
      font-weight: 700;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    .auth-tagline {
      font-size: var(--text-xs);
      color: var(--text-muted);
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
  readonly title = input.required<string>();
  readonly subtitle = input('');
  protected readonly brand = inject(BrandService);
  /** Si el logo no carga se muestran las iniciales. */
  protected readonly logoFailed = linkedSignal({ source: () => this.brand.brand().logoUrl, computation: () => false });
  protected readonly year = new Date().getFullYear();
  protected readonly version = APP_VERSION;
}
