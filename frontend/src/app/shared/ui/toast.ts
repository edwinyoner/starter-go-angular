import { ChangeDetectionStrategy, Component, Injectable, inject, signal } from '@angular/core';

export interface Toast {
  id: number;
  kind: 'success' | 'danger' | 'info';
  text: string;
}

const DURATION_MS = 4_500;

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
    this.toasts.update((list) => [...list.slice(-3), { id, kind, text }]);
    setTimeout(() => this.dismiss(id), kind === 'danger' ? DURATION_MS * 2 : DURATION_MS);
  }
}

/** Contenedor de avisos (uno solo, en el Shell). aria-live: los lectores de pantalla los leen. */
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
        </div>
      }
    </div>
  `,
  styles: `
    .toasts {
      position: fixed;
      right: var(--space-4);
      bottom: var(--space-4);
      z-index: 1100;
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      width: min(400px, calc(100vw - 2rem));
    }
    .toast {
      align-items: center;
      box-shadow: var(--shadow-md);
      border-color: var(--border);
      background-color: var(--surface);
      background-image: linear-gradient(var(--toast-tint), var(--toast-tint));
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
