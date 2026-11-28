import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { filter, switchMap, tap } from 'rxjs';

import { toApiError } from '../../../core/http/api-error';
import { generatePassword } from '../../../shared/forms/password';
import { ConfirmService } from '../../../shared/ui/confirm-dialog';
import { ToastService } from '../../../shared/ui/toast';
import { UsersService } from '../users.service';
import { User } from '../users.models';

/**
 * "Reenviar credenciales" dentro de Editar usuario: para cuando el usuario
 * avisa que no le llegó el correo o perdió su contraseña.
 *
 * Como en el alta, la contraseña se genera sola y NUNCA se muestra: solo
 * llega al correo del usuario. Es una acción aparte del formulario (no espera
 * a "Guardar cambios") y pide confirmación porque reemplaza la contraseña.
 * Si la cuenta no verificó su correo, el mensaje incluye el enlace para
 * hacerlo; si ya lo verificó, sus sesiones abiertas se cierran.
 * Si el correo no sale, la API no cambia nada (409 EMAIL_SEND_FAILED).
 */
@Component({
  selector: 'app-user-credentials',
  template: `
    <div class="head">
      <strong><i class="fa-solid fa-paper-plane" aria-hidden="true"></i> Reenviar credenciales</strong>
      <span class="text-muted">
        ¿No le llegó el correo o perdió su contraseña? Envíale una nueva
        @if (!user().emailVerified) {
          con el enlace para verificar su correo.
        } @else {
          (sus sesiones abiertas se cerrarán).
        }
      </span>
    </div>
    <div class="secret">
      @for (g of [generation()]; track g) {
        <span class="secret-icon"><i class="fa-solid fa-lock" aria-hidden="true"></i></span>
      }
      <span class="secret-text">
        <span class="secret-mask" aria-label="Contraseña oculta">{{ mask() }}</span>
        <span class="text-muted">Contraseña nueva, generada y oculta.</span>
      </span>
      <button type="button" class="btn btn-sm" (click)="regenerate()" title="Generar otra contraseña" [disabled]="sending()">
        <i class="fa-solid fa-rotate" aria-hidden="true"></i> Otra
      </button>
    </div>
    <!-- Turquesa (como "ver"): distinto del verde de Guardar, para no confundir las dos acciones. -->
    <button type="button" class="btn btn-sm btn-view send" (click)="send()" [disabled]="sending()" [title]="'Se enviará a ' + user().email">
      @if (sending()) {
        <span class="spinner"></span> Enviando...
      } @else {
        <i class="fa-solid fa-paper-plane" aria-hidden="true"></i> Enviar nueva credencial
      }
    </button>
  `,
  styleUrl: './user-credentials.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserCredentials {
  private readonly api = inject(UsersService);
  private readonly confirm = inject(ConfirmService);
  private readonly toast = inject(ToastService);

  readonly user = input.required<User>();
  /** Se avisa al padre para que recargue los datos del usuario. */
  readonly sent = output<void>();

  /** Solo en memoria: nunca se pinta. */
  private readonly password = signal(generatePassword());
  protected readonly generation = signal(0);
  protected readonly mask = computed(() => '•'.repeat(this.password().length));
  protected readonly sending = signal(false);

  protected regenerate(): void {
    this.password.set(generatePassword());
    this.generation.update((n) => n + 1);
  }

  protected send(): void {
    const u = this.user();
    this.confirm
      .ask({
        title: 'Reenviar credenciales',
        message: `Se reemplazará la contraseña de ${u.fullName} y se enviará la nueva a ${u.email}.`,
        confirmText: 'Enviar',
        kind: 'primary',
        icon: 'fa-solid fa-paper-plane',
      })
      .pipe(
        filter(Boolean),
        tap(() => this.sending.set(true)),
        switchMap(() => this.api.resendCredentials(u.id, this.password())),
      )
      .subscribe({
        next: () => {
          this.sending.set(false);
          this.toast.success(`Credenciales enviadas a ${u.email}.`);
          // La enviada ya no sirve para otro envío: se prepara una nueva.
          this.regenerate();
          this.sent.emit();
        },
        error: (err: unknown) => {
          this.sending.set(false);
          this.toast.error(toApiError(err).message);
        },
      });
  }
}
