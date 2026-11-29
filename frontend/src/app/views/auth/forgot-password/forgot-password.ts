import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';

import { toApiError } from '../../../core/http/api-error';
import { AccountService } from '../../../core/auth/account.service';
import { AuthLayout } from '../../../layout/auth-layout/auth-layout';

/**
 * Pide el enlace para restablecer la contraseña. La API responde lo mismo
 * exista o no el correo, y el panel muestra ese mensaje tal cual: así nadie
 * puede usar esta pantalla para averiguar qué correos tienen cuenta.
 */
@Component({
  selector: 'app-forgot-password',
  imports: [ReactiveFormsModule, RouterLink, AuthLayout],
  template: `
    <app-auth-layout heading="Recuperar contraseña" subtitle="Te enviaremos un enlace para crear una nueva.">
      @if (sent(); as message) {
        <div class="alert alert-success" role="status">
          <i class="fa-solid fa-envelope-circle-check" aria-hidden="true"></i>
          <span>{{ message }}</span>
        </div>
        <a class="btn btn-primary btn-block" routerLink="/login" style="margin-top: var(--space-4)">Volver al inicio de sesión</a>
      } @else {
        @if (error()) {
          <div class="alert alert-danger" role="alert">
            <i class="fa-solid fa-circle-xmark" aria-hidden="true"></i><span>{{ error() }}</span>
          </div>
        }
        <form class="stack" [formGroup]="form" (ngSubmit)="submit()" novalidate style="margin-top: var(--space-4)">
          <div class="field">
            <label class="label" for="email">Correo</label>
            <input
              id="email"
              class="input"
              type="email"
              autocomplete="username"
              [formControl]="email"
              [class.is-invalid]="email.invalid && email.touched"
              [attr.aria-invalid]="email.invalid && email.touched"
              aria-describedby="email-error"
            />
            @if (email.invalid && email.touched) {
              <span class="field-error" id="email-error">Ingresa un correo válido.</span>
            }
          </div>
          <button type="submit" class="btn btn-primary btn-block" [disabled]="loading()">
            @if (loading()) {
              <span class="spinner"></span> Enviando...
            } @else {
              Enviar enlace
            }
          </button>
          <a routerLink="/login" class="text-right">Volver al inicio de sesión</a>
        </form>
      }
    </app-auth-layout>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ForgotPassword {
  private readonly account = inject(AccountService);

  protected readonly email = new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email] });
  // El FormGroup hace que (ngSubmit) funcione: sin él, el <form> se enviaría
  // como un formulario HTML normal y recargaría la página.
  protected readonly form = new FormGroup({ email: this.email });
  protected readonly loading = signal(false);
  protected readonly sent = signal<string | null>(null);
  protected readonly error = signal<string | null>(null);

  protected submit(): void {
    if (this.email.invalid || this.loading()) {
      this.email.markAsTouched();
      return;
    }
    this.loading.set(true);
    this.error.set(null);
    this.account.forgotPassword(this.email.value.trim()).subscribe({
      next: (message) => this.sent.set(message),
      error: (err: unknown) => {
        this.loading.set(false);
        this.error.set(toApiError(err).message);
      },
    });
  }
}
