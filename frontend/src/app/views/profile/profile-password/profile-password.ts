import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';

import { AuthService } from '../../../core/auth/auth.service';
import { toApiError } from '../../../core/http/api-error';
import { PASSWORD_POLICY_MESSAGE, applyServerErrors, matchFields, passwordPolicy } from '../../../shared/forms/validators';
import { PasswordInput } from '../../../shared/ui/password-input';
import { ProfileService } from '../profile.service';

/**
 * Cambiar mi contraseña (GET /profile/password).
 *
 * Pantalla propia, separada de Mi perfil (que es solo lectura). Cambiarla
 * cierra todas las sesiones en la API, incluida esta; por eso al terminar se
 * lleva al login con el motivo ("Tu contraseña fue cambiada...").
 */
@Component({
  selector: 'app-profile-password',
  imports: [ReactiveFormsModule, RouterLink, PasswordInput],
  templateUrl: './profile-password.html',
  styleUrl: './profile-password.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfilePassword {
  private readonly api = inject(ProfileService);
  private readonly auth = inject(AuthService);

  protected readonly policy = PASSWORD_POLICY_MESSAGE;

  protected readonly form = new FormGroup(
    {
      currentPassword: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
      newPassword: new FormControl('', { nonNullable: true, validators: [Validators.required, passwordPolicy] }),
      confirmPassword: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    },
    { validators: matchFields('newPassword', 'confirmPassword') },
  );

  protected readonly saving = signal(false);
  protected readonly error = signal<string | null>(null);

  protected invalid(name: keyof typeof this.form.controls): boolean {
    const c = this.form.controls[name];
    return c.invalid && c.touched;
  }

  protected mismatch(): boolean {
    return this.form.hasError('mismatch') && this.form.controls.confirmPassword.touched;
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    this.saving.set(true);
    this.error.set(null);
    this.api.changePassword(this.form.getRawValue()).subscribe({
      // Las sesiones ya no valen: se cierra esta con el motivo.
      next: () => this.auth.endSession('PASSWORD_CHANGED'),
      error: (err: unknown) => {
        this.saving.set(false);
        const e = toApiError(err);
        if (!applyServerErrors(this.form, e.validationErrors)) this.error.set(e.message);
      },
    });
  }
}
