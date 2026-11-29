import { ChangeDetectionStrategy, Component, OnInit, inject, input, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';

import { toApiError } from '../../../core/http/api-error';
import { AccountService } from '../../../core/auth/account.service';
import { AuthLayout } from '../../../layout/auth-layout/auth-layout';

type State =
  | { kind: 'loading' }
  | { kind: 'ok'; message: string }
  /** 409: el enlace ya se usó o el correo ya estaba verificado. No es un problema. */
  | { kind: 'already'; message: string }
  /** 400: inválido, reemplazado o vencido. Se ofrece pedir otro. */
  | { kind: 'failed'; message: string };

/**
 * Destino del enlace del correo de verificación. Abre con ?token=..., lo
 * envía a la API y muestra el resultado. Sin guard de "no autenticado": el
 * usuario puede abrir el enlace aunque tenga una sesión abierta en el panel.
 */
@Component({
  selector: 'app-verify-email',
  imports: [ReactiveFormsModule, RouterLink, AuthLayout],
  template: `
    <app-auth-layout heading="Verificación de correo">
      @switch (state().kind) {
        @case ('loading') {
          <p class="row text-muted" role="status"><span class="spinner"></span> Verificando tu correo...</p>
        }
        @case ('ok') {
          <div class="alert alert-success" role="status">
            <i class="fa-solid fa-circle-check" aria-hidden="true"></i><span>{{ message() }}</span>
          </div>
          <a class="btn btn-primary btn-block" routerLink="/login" style="margin-top: var(--space-4)">Iniciar sesión</a>
        }
        @case ('already') {
          <div class="alert alert-info" role="status">
            <i class="fa-solid fa-circle-info" aria-hidden="true"></i><span>{{ message() }}</span>
          </div>
          <a class="btn btn-primary btn-block" routerLink="/login" style="margin-top: var(--space-4)">Iniciar sesión</a>
        }
        @case ('failed') {
          <div class="alert alert-danger" role="alert">
            <i class="fa-solid fa-link-slash" aria-hidden="true"></i><span>{{ message() }}</span>
          </div>
          @if (resent(); as r) {
            <div class="alert alert-success" role="status" style="margin-top: var(--space-3)">
              <i class="fa-solid fa-envelope-circle-check" aria-hidden="true"></i><span>{{ r }}</span>
            </div>
          } @else {
            <form class="stack" [formGroup]="form" (ngSubmit)="resend()" novalidate style="margin-top: var(--space-4)">
              <div class="field">
                <label class="label" for="email">Pide un enlace nuevo</label>
                <input
                  id="email"
                  class="input"
                  type="email"
                  autocomplete="username"
                  placeholder="tu correo"
                  [formControl]="email"
                  [class.is-invalid]="email.invalid && email.touched"
                />
              </div>
              <button type="submit" class="btn btn-primary btn-block" [disabled]="sending()">
                @if (sending()) {
                  <span class="spinner"></span>
                }
                Enviar enlace nuevo
              </button>
            </form>
          }
          <a routerLink="/login" class="text-right" style="display: block; margin-top: var(--space-3)">Volver al inicio de sesión</a>
        }
      }
    </app-auth-layout>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class VerifyEmail implements OnInit {
  private readonly account = inject(AccountService);

  readonly token = input<string>();

  protected readonly state = signal<State>({ kind: 'loading' });
  protected readonly email = new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email] });
  // El FormGroup hace que (ngSubmit) funcione: sin él, el <form> se enviaría
  // como un formulario HTML normal y recargaría la página.
  protected readonly form = new FormGroup({ email: this.email });
  protected readonly sending = signal(false);
  protected readonly resent = signal<string | null>(null);

  protected message(): string {
    const s = this.state();
    return s.kind === 'loading' ? '' : s.message;
  }

  ngOnInit(): void {
    const token = this.token();
    if (!token) {
      this.state.set({ kind: 'failed', message: 'El enlace está incompleto. Ábrelo de nuevo desde el correo.' });
      return;
    }
    this.account.verifyEmail(token).subscribe({
      next: (message) => this.state.set({ kind: 'ok', message }),
      error: (err: unknown) => {
        const e = toApiError(err);
        this.state.set({ kind: e.status === 409 ? 'already' : 'failed', message: e.message });
      },
    });
  }

  protected resend(): void {
    if (this.email.invalid || this.sending()) {
      this.email.markAsTouched();
      return;
    }
    this.sending.set(true);
    this.account.resendVerification(this.email.value.trim()).subscribe({
      next: (message) => this.resent.set(message),
      error: (err: unknown) => {
        this.sending.set(false);
        this.resent.set(null);
        this.state.set({ kind: 'failed', message: toApiError(err).message });
      },
    });
  }
}
