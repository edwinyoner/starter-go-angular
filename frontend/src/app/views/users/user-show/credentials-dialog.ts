import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';

import { toApiError } from '../../../core/http/api-error';
import { PASSWORD_POLICY_MESSAGE, applyServerErrors, passwordPolicy } from '../../../shared/forms/validators';
import { generatePassword } from '../../../shared/forms/password';
import { PasswordInput } from '../../../shared/ui/password-input';
import { UsersService } from '../users.service';
import { User } from '../users.models';

/**
 * "Enviar credenciales": el admin fija una contraseña y la API la envía por
 * correo (con el enlace de verificación si la cuenta aún no lo verificó).
 * Si el correo no sale, la API no cambia la contraseña (409 EMAIL_SEND_FAILED)
 * y aquí se muestra el error sin cerrar el diálogo.
 */
@Component({
  selector: 'app-credentials-dialog',
  imports: [ReactiveFormsModule, PasswordInput],
  template: `
    <form class="dialog" [formGroup]="form" (ngSubmit)="submit()" novalidate aria-labelledby="cred-title">
      <div class="card-header">
        <i class="fa-solid fa-paper-plane" aria-hidden="true"></i>
        <h2 id="cred-title">Enviar credenciales</h2>
      </div>
      <div class="card-body stack">
        <p class="text-muted" style="margin: 0">
          Se enviará a <strong>{{ user.email }}</strong> una contraseña nueva.
          @if (!user.emailVerified) {
            Incluye el enlace para verificar su correo y activar la cuenta.
          } @else {
            Sus sesiones abiertas se cerrarán.
          }
        </p>
        @if (error()) {
          <div class="alert alert-danger" role="alert"><i class="fa-solid fa-circle-xmark" aria-hidden="true"></i> {{ error() }}</div>
        }
        <div class="field">
          <label class="label" for="cred-password">Contraseña</label>
          <div class="row" style="flex-wrap: nowrap">
            <app-password-input
              class="spacer"
              inputId="cred-password"
              autocomplete="new-password"
              [control]="form.controls.password"
              [invalid]="form.controls.password.invalid && form.controls.password.touched"
              describedBy="cred-help"
            />
            <button type="button" class="btn" (click)="generate()">
              <i class="fa-solid fa-wand-magic-sparkles" aria-hidden="true"></i> Generar
            </button>
          </div>
          <span
            id="cred-help"
            [class]="form.controls.password.invalid && form.controls.password.touched ? 'field-error' : 'field-hint'"
          >
            {{ form.controls.password.errors?.['server'] ?? policy }}
          </span>
        </div>
      </div>
      <div class="card-footer">
        <button type="button" class="btn" (click)="ref.close(false)">Cancelar</button>
        <button type="submit" class="btn btn-primary" [disabled]="sending()">
          @if (sending()) {
            <span class="spinner"></span> Enviando...
          } @else {
            <i class="fa-solid fa-paper-plane" aria-hidden="true"></i> Enviar
          }
        </button>
      </div>
    </form>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CredentialsDialog {
  private readonly api = inject(UsersService);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
  protected readonly user = inject<User>(DIALOG_DATA);

  protected readonly policy = PASSWORD_POLICY_MESSAGE;
  protected readonly form = new FormGroup({
    password: new FormControl(generatePassword(), { nonNullable: true, validators: [Validators.required, passwordPolicy] }),
  });
  protected readonly sending = signal(false);
  protected readonly error = signal<string | null>(null);

  protected generate(): void {
    this.form.controls.password.setValue(generatePassword());
  }

  protected submit(): void {
    if (this.form.invalid || this.sending()) {
      this.form.markAllAsTouched();
      return;
    }
    this.sending.set(true);
    this.error.set(null);
    this.api.resendCredentials(this.user.id, this.form.controls.password.value).subscribe({
      next: () => this.ref.close(true),
      error: (err: unknown) => {
        const e = toApiError(err);
        this.sending.set(false);
        if (!applyServerErrors(this.form, e.validationErrors)) this.error.set(e.message);
      },
    });
  }
}
