import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, Injectable, inject } from '@angular/core';
import { Observable, map } from 'rxjs';

export interface ConfirmOptions {
  title: string;
  message: string;
  confirmText: string;
  /** Color del botón según la acción (convención de botones). */
  kind: 'delete' | 'create' | 'edit' | 'primary';
  icon?: string;
}

/**
 * Diálogo de confirmación accesible (Angular CDK Dialog): atrapa el foco,
 * se cierra con Esc y devuelve el foco al botón que lo abrió.
 */
@Component({
  selector: 'app-confirm-dialog',
  template: `
    <div class="dialog" role="alertdialog" aria-labelledby="confirm-title" aria-describedby="confirm-message">
      <div class="card-header">
        @if (data.icon) {
          <i [class]="data.icon + ' icon icon-' + data.kind" aria-hidden="true"></i>
        }
        <h2 id="confirm-title">{{ data.title }}</h2>
      </div>
      <div class="card-body">
        <p id="confirm-message">{{ data.message }}</p>
      </div>
      <div class="card-footer">
        <button type="button" class="btn btn-cancel" (click)="ref.close(false)" cdkFocusInitial><i class="fa-solid fa-xmark" aria-hidden="true"></i> Cancelar</button>
        <button type="button" [class]="'btn btn-' + data.kind" (click)="ref.close(true)">{{ data.confirmText }}</button>
      </div>
    </div>
  `,
  styles: `
    .icon {
      font-size: 1.25rem;
    }
    .icon-delete {
      color: var(--action-delete);
    }
    .icon-create {
      color: var(--action-create);
    }
    .icon-edit {
      color: var(--action-edit);
    }
    p {
      margin: 0;
      white-space: pre-line;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConfirmDialog {
  protected readonly data = inject<ConfirmOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
}

/** Abre el diálogo y responde true solo si el usuario confirmó. */
@Injectable({ providedIn: 'root' })
export class ConfirmService {
  private readonly dialog = inject(Dialog);

  ask(options: ConfirmOptions): Observable<boolean> {
    return this.dialog
      .open<boolean>(ConfirmDialog, { data: options, backdropClass: ['cdk-overlay-dark-backdrop', 'app-backdrop'] })
      .closed.pipe(map((v) => v === true));
  }
}
