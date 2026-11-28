import { ChangeDetectionStrategy, Component, Injectable, inject, signal } from '@angular/core';

export interface Toast {
  id: number;
  kind: 'success' | 'danger' | 'info';
  text: string;
  /** Duración en ms (la barra inferior la muestra corriendo). */
  ms: number;
}

/** Éxito e información: 5 s. Los errores duran el doble: hay que leerlos con calma. */
const DURATION_MS = 5_000;

/**
 * Avisos breves ("Usuario creado", "No se pudo eliminar...").
 *
 * Viven en memoria a propósito: sobreviven a la navegación (crear un usuario
 * y saltar a su detalle muestra el aviso allá), pero NO a recargar la página,
 * así el mensaje de éxito no reaparece con F5.
 */
@Injectable({ providedIn: 'root' })
export class ToastService {
  private seq = 0;
  readonly toasts = signal<Toast[]>([]);

  success(text: string): void {
    this.push('success', text);
  }

  error(text: string): void {
    this.push('danger', text);
  }

  info(text: string): void {
    this.push('info', text);
  }

  dismiss(id: number): void {
    this.toasts.update((list) => list.filter((t) => t.id !== id));
  }

  private push(kind: Toast['kind'], text: string): void {
    const id = ++this.seq;
    const ms = kind === 'danger' ? DURATION_MS * 2 : DURATION_MS;
    this.toasts.update((list) => [...list.slice(-3), { id, kind, text, ms }]);
    setTimeout(() => this.dismiss(id), ms);
  }
}

/**
 * Contenedor de avisos (uno solo, en el Shell), arriba y al centro, justo bajo
 * la barra superior: es donde se mira primero. Entran deslizándose y una
 * barra fina muestra cuánto falta para que se cierren.
 * aria-live: los lectores de pantalla los leen.
 */
@Component({
  selector: 'app-toasts',
  template: `
    <div class="toasts" aria-live="polite">
      @for (t of toasts(); track t.id) {
        <div [class]="'alert alert-' + t.kind + ' toast'" [attr.role]="t.kind === 'danger' ? 'alert' : 'status'">
          <i
            class="fa-solid"
            [class.fa-circle-check]="t.kind === 'success'"
            [class.fa-circle-xmark]="t.kind === 'danger'"
            [class.fa-circle-info]="t.kind === 'info'"
            aria-hidden="true"
          ></i>
          <span class="spacer">{{ t.text }}</span>
          <button type="button" class="btn btn-ghost btn-icon btn-sm" (click)="dismiss(t.id)" aria-label="Cerrar aviso">
            <i class="fa-solid fa-xmark" aria-hidden="true"></i>
          </button>
          <span class="timer" [style.animation-duration.ms]="t.ms" aria-hidden="true"></span>
        </div>
      }
    </div>
  `,
  styles: `
    .toasts {
      position: fixed;
      top: calc(var(--header-height) + var(--space-3));
      left: 50%;
      transform: translateX(-50%);
      z-index: 1100;
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      width: min(440px, calc(100vw - 2rem));
    }
    .toast {
      position: relative;
      overflow: hidden;
      align-items: center;
      animation: drop 0.25s ease-out;
      box-shadow: var(--shadow-md);
      border-color: var(--border);
      background-color: var(--surface);
      background-image: linear-gradient(var(--toast-tint), var(--toast-tint));
    }
    @keyframes drop {
      from {
        opacity: 0;
        transform: translateY(-12px);
      }
    }
    /* Barra que se vacía durante la duración del aviso. */
    .timer {
      position: absolute;
      left: 0;
      bottom: 0;
      height: 3px;
      width: 100%;
      background: currentColor;
      opacity: 0.45;
      transform-origin: left;
      animation: shrink linear forwards;
    }
    @keyframes shrink {
      to {
        transform: scaleX(0);
      }
    }
    @media (prefers-reduced-motion: reduce) {
      .toast,
      .timer {
        animation: none;
      }
    }
    .alert-success.toast {
      --toast-tint: var(--success-soft);
    }
    .alert-danger.toast {
      --toast-tint: var(--danger-soft);
    }
    .alert-info.toast {
      --toast-tint: var(--info-soft);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Toasts {
  private readonly service = inject(ToastService);
  protected readonly toasts = this.service.toasts;
  protected dismiss(id: number): void {
    this.service.dismiss(id);
  }
}
