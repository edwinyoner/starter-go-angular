import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';

import { Avatar } from './avatar';

/** Mismos límites que el backend (platform/imaging). */
export const PICTURE_TYPES = ['image/jpeg', 'image/png', 'image/webp'];
export const PICTURE_MAX_BYTES = 2 * 1024 * 1024;

/** Revisa tipo y tamaño antes de subir: ahorra subir 2 MB para recibir un 400. */
export function checkPicture(file: File): string | null {
  if (!PICTURE_TYPES.includes(file.type)) return 'La imagen debe ser JPG, PNG o WebP.';
  if (file.size > PICTURE_MAX_BYTES) return 'La imagen no puede superar 2 MB.';
  return null;
}

/**
 * Foto de perfil con botones para subir, reemplazar o quitar. No llama a la
 * API: emite el archivo elegido y quien lo usa lo envía. Solo lo usa Mi perfil
 * (/auth/profile/picture): la foto la cambia únicamente su dueño.
 */
@Component({
  selector: 'app-picture-editor',
  imports: [Avatar],
  template: `
    <div class="picture">
      <app-avatar [src]="src()" [name]="name()" size="lg" />
      @if (editable()) {
        <div class="row actions">
          <label class="btn btn-sm" [class.disabled]="busy()">
            @if (busy()) {
              <span class="spinner"></span>
            } @else {
              <i class="fa-solid fa-camera" aria-hidden="true"></i>
            }
            {{ src() ? 'Cambiar foto' : 'Subir foto' }}
            <input
              type="file"
              class="sr-only"
              [accept]="accept"
              [disabled]="busy()"
              (change)="pick($event)"
            />
          </label>
          @if (src()) {
            <button type="button" class="btn btn-sm btn-ghost text-danger" (click)="remove.emit()" [disabled]="busy()">
              <i class="fa-solid fa-trash" aria-hidden="true"></i> Quitar
            </button>
          }
        </div>
        <span class="field-hint">JPG, PNG o WebP de hasta 2 MB.</span>
      }
    </div>
  `,
  styles: `
    .picture {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: var(--space-2);
      text-align: center;
    }
    .actions {
      justify-content: center;
    }
    label.btn:focus-within {
      box-shadow: var(--focus-ring);
    }
    label.disabled {
      opacity: 0.55;
      pointer-events: none;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PictureEditor {
  readonly src = input<string | null>(null);
  readonly name = input('');
  readonly editable = input(false);
  readonly busy = input(false);
  readonly upload = output<File>();
  readonly remove = output<void>();
  /** Error de validación local (tipo o tamaño). */
  readonly invalid = output<string>();

  protected readonly accept = PICTURE_TYPES.join(',');

  protected pick(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = ''; // permite elegir el mismo archivo otra vez
    if (!file) return;
    const problem = checkPicture(file);
    if (problem) this.invalid.emit(problem);
    else this.upload.emit(file);
  }
}
