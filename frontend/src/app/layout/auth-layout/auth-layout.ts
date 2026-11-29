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
        @let company = b.name.trim();
        @let system = b.systemName.trim();
        @let logo = logoOk() ? b.logoUrl : null;
        <!-- Cabecera de la marca (decisión del proyecto):
               - con logo: el logo (tal como se subió) y debajo el nombre del sistema;
               - sin logo (o si no carga): el nombre de la empresa y debajo el del sistema;
               - sin logo ni nombre de la empresa: solo el nombre del sistema.
             El pie lleva el nombre comercial: los derechos son de la empresa. -->
        @if (logo || company || system) {
          <div class="auth-brand">
            @if (logo) {
              <img class="auth-logo" [src]="logo" [alt]="company || system" (error)="logoOk.set(false)" />
              @if (system) {
                <div class="auth-system">{{ system }}</div>
              }
            } @else if (company) {
              <div class="auth-name">{{ company }}</div>
              @if (system) {
                <div class="auth-system">{{ system }}</div>
              }
            } @else {
              <div class="auth-name">{{ system }}</div>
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
        var(--bg);      /* Botones principales más vivos solo en las pantallas de acceso
         (decisión del proyecto): azul de Bootstrap, igual en ambos temas,
         con texto blanco. Se cambian las variables y no la clase, así
         btn-primary de cada vista (Ingresar, Enviar enlace...) lo toma solo. */
      --action-primary: #0d6efd;
      --action-primary-hover: #0b5ed7;
      --action-primary-text: #ffffff;
    }
    .auth-card {
      width: min(420px, 100%);
      overflow: hidden;
    }
    .auth-brand {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-4) var(--space-5);
      /* Sin franja de color (decisión del proyecto): mismo fondo que la tarjeta y
         una línea fina que la separa del formulario. */
      border-bottom: 1px solid var(--border);
      color: var(--text);
      text-align: center;
    }
    /* El logo tal como se subió (sin recortar), en un alto fijo y sin
       deformarse; si es muy ancho, lo limita el ancho de la tarjeta. */
    .auth-logo {
      display: block;
      height: 120px;
      width: auto;
      max-width: 100%;
      object-fit: contain;
    }
    /* Sin logo: el nombre grande, en hasta dos líneas. */
    .auth-name {
      font-size: var(--text-xl);
      font-weight: 700;
      line-height: 1.25;
      letter-spacing: 0.06em;
      text-transform: uppercase;
      display: -webkit-box;
      -webkit-line-clamp: 2;
      -webkit-box-orient: vertical;
      overflow: hidden;
    }
    /* Nombre del sistema bajo el logo o bajo el nombre de la empresa. */
    .auth-system {
      font-size: 1.25rem;
      font-weight: 600;
      line-height: 1.3;
      color: var(--primary-text);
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
  /** ¿Cargó el logo? Vuelve a true si cambia (p. ej. se sube otro). */
  protected readonly logoOk = linkedSignal({ source: () => this.brand.brand().logoUrl, computation: () => true });
  protected readonly year = new Date().getFullYear();
  protected readonly version = APP_VERSION;
}
