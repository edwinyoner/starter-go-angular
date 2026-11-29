import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';

import { toApiError } from '../../../core/http/api-error';
import { AccountService } from '../../../core/auth/account.service';
import { AuthLayout } from '../../../layout/auth-layout/auth-layout';
import { PASSWORD_POLICY_MESSAGE, applyServerErrors, matchFields, passwordPolicy } from '../../../shared/forms/validators';
import { PasswordInput } from '../../../shared/ui/password-input';

/** Códigos que significan "este enlace ya no sirve": se ofrece pedir otro. */
const LINK_ERRORS = new Set(['TOKEN_INVALID', 'TOKEN_EXPIRED', 'TOKEN_USED']);

@Component({
  selector: 'app-reset-password',
  imports: [ReactiveFormsModule, RouterLink, AuthLayout, PasswordInput],
  template: `
    <app-auth-layout heading="Nueva contraseña" subtitle="Elige la contraseña con la que vas a ingresar.">
      @if (!token()) {
        <div class="alert alert-danger" role="alert">
          <i class="fa-solid fa-link-slash" aria-hidden="true"></i>
          <span>El enlace está incompleto. Ábrelo de nuevo desde el correo o pide uno nuevo.</span>
        </div>
        <a class="btn btn-primary btn-block" routerLink="/forgot-password" style="margin-top: var(--space-4)">Pedir un enlace nuevo</a>
      } @else if (linkError(); as message) {
        <div class="alert alert-danger" role="alert">
          <i class="fa-solid fa-link-slash" aria-hidden="true"></i><span>{{ message }}</span>
        </div>
        <a class="btn btn-primary btn-block" routerLink="/forgot-password" style="margin-top: var(--space-4)">Pedir un enlace nuevo</a>
      } @else {
        @if (error()) {
          <div class="alert alert-danger" role="alert">
            <i class="fa-solid fa-circle-xmark" aria-hidden="true"></i><span>{{ error() }}</span>
          </div>
        }
        <form class="stack" [formGroup]="form" (ngSubmit)="submit()" novalidate style="margin-top: var(--space-4)">
          <div class="field">
            <label class="label" for="newPassword">Nueva contraseña</label>
            <app-password-input
              inputId="newPassword"
              autocomplete="new-password"
              [control]="form.controls.newPassword"
              [invalid]="invalid('newPassword')"
              describedBy="newPassword-help"
            />
            <span [class]="invalid('newPassword') ? 'field-error' : 'field-hint'" id="newPassword-help">
              {{ form.controls.newPassword.errors?.['server'] ?? policy }}
            </span>
          </div>
          <div class="field">
            <label class="label" for="confirmPassword">Repite la contraseña</label>
            <app-password-input
              inputId="confirmPassword"
              autocomplete="new-password"
              [control]="form.controls.confirmPassword"
              [invalid]="mismatch() || invalid('confirmPassword')"
              describedBy="confirmPassword-error"
            />
            @if (mismatch() || invalid('confirmPassword')) {
              <span class="field-error" id="confirmPassword-error">
                {{ form.controls.confirmPassword.errors?.['server'] ?? 'Las contraseñas no coinciden.' }}
              </span>
            }
          </div>
          <button type="submit" class="btn btn-create btn-block" [disabled]="loading()">
            @if (loading()) {
              <span class="spinner"></span> Guardando...
            } @else {
              <i class="fa-solid fa-floppy-disk" aria-hidden="true"></i> Guardar contraseña
            }
          </button>
        </form>
      }
    </app-auth-layout>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ResetPassword {
  private readonly account = inject(AccountService);
  private readonly router = inject(Router);

  /** ?token= del enlace del correo (withComponentInputBinding). */
  readonly token = input<string>();

  protected readonly policy = PASSWORD_POLICY_MESSAGE;
  protected readonly form = new FormGroup(
    {
      newPassword: new FormControl('', { nonNullable: true, validators: [Validators.required, passwordPolicy] }),
      confirmPassword: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    },
    { validators: matchFields('newPassword', 'confirmPassword') },
  );
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly linkError = signal<string | null>(null);

  protected invalid(name: 'newPassword' | 'confirmPassword'): boolean {
    const c = this.form.controls[name];
    return c.invalid && c.touched;
  }

  protected mismatch(): boolean {
    return this.form.hasError('mismatch') && this.form.controls.confirmPassword.touched;
  }

  protected submit(): void {
    const token = this.token();
    if (!token || this.form.invalid || this.loading()) {
      this.form.markAllAsTouched();
      return;
    }
    this.loading.set(true);
    this.error.set(null);
    const v = this.form.getRawValue();
    this.account.resetPassword(token, v.newPassword, v.confirmPassword).subscribe({
      next: () => void this.router.navigate(['/login'], { queryParams: { passwordReset: true } }),
      error: (err: unknown) => {
        const e = toApiError(err);
        this.loading.set(false);
        if (e.code && LINK_ERRORS.has(e.code)) {
          this.linkError.set(e.message);
        } else if (!applyServerErrors(this.form, e.validationErrors)) {
          this.error.set(e.message);
        }
      },
    });
  }
}
