import { toSignal } from '@angular/core/rxjs-interop';
import { AfterViewInit, ChangeDetectionStrategy, Component, ElementRef, OnDestroy, OnInit, inject, signal, viewChild } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { toApiError } from '../../../core/http/api-error';
import { AccountService } from '../../../core/auth/account.service';
import { AuthService } from '../../../core/auth/auth.service';
import { CaptchaService } from '../../../core/auth/captcha.service';
import { forgetRememberedLogin, readRememberedLogin, saveRememberedLogin } from '../../../core/auth/remembered-login';
import { isSessionEndReason, isVoluntary, sessionEndMessage } from '../../../core/auth/session-end';
import { AuthLayout } from '../../../layout/auth-layout/auth-layout';
import { applyServerErrors, safeReturnUrl } from '../../../shared/forms/validators';
import { PasswordInput } from '../../../shared/ui/password-input';

type Notice = { kind: 'success' | 'warning' | 'danger' | 'info'; text: string };

@Component({
  selector: 'app-login',
  imports: [ReactiveFormsModule, RouterLink, AuthLayout, PasswordInput],
  templateUrl: './login.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Login implements OnInit, AfterViewInit, OnDestroy {
  private readonly auth = inject(AuthService);
  private readonly account = inject(AccountService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly captcha = inject(CaptchaService);

  /** Contenedor del captcha (Turnstile aparece aquí solo si pide un clic). */
  private readonly captchaBox = viewChild.required<ElementRef<HTMLElement>>('captchaBox');
  protected readonly captchaProvider = toSignal(this.captcha.config$, { initialValue: { provider: 'none' as const } });

  protected readonly form = new FormGroup({
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email] }),
    password: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    // Obligatorio: nadie entra con un rol que no eligió.
    selectedRole: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    rememberMe: new FormControl(false, { nonNullable: true }),
  });

  protected readonly roles = signal<string[]>([]);
  protected readonly loading = signal(false);
  protected readonly notice = signal<Notice | null>(null);
  /** Se ofrece reenviar la verificación cuando el login dice EMAIL_NOT_VERIFIED. */
  protected readonly canResend = signal(false);
  protected readonly resending = signal(false);
  private returnUrl = '/dashboard';

  ngOnInit(): void {
    const q = this.route.snapshot.queryParamMap;
    this.returnUrl = safeReturnUrl(q.get('returnUrl')) ?? '/dashboard';

    // Mensajes que llegan por la URL: motivo del cierre, correo verificado
    // (redirección de la API) o contraseña restablecida.
    const reason = q.get('reason');
    if (isSessionEndReason(reason) && sessionEndMessage(reason)) {
      this.notice.set({ kind: isVoluntary(reason) ? 'success' : 'warning', text: sessionEndMessage(reason) });
    } else if (q.get('verified') === 'true') {
      this.notice.set({ kind: 'success', text: 'Tu correo fue verificado. Ya puedes iniciar sesión.' });
    } else if (q.get('passwordReset') === 'true') {
      this.notice.set({ kind: 'success', text: 'Tu contraseña fue restablecida. Inicia sesión con la nueva.' });
    }
    // Se quitan de la URL para que el aviso no reaparezca al recargar.
    if (reason || q.has('verified') || q.has('passwordReset')) {
      void this.router.navigate([], {
        queryParams: { returnUrl: this.returnUrl === '/dashboard' ? null : this.returnUrl },
        replaceUrl: true,
      });
    }

    const remembered = readRememberedLogin();
    if (remembered) {
      this.form.patchValue({ email: remembered.email, rememberMe: true });
    }
    this.auth.loginRoles().subscribe({
      next: (r) => {
        this.roles.set(r);
        // El select no tiene opción vacía: se elige el perfil recordado (si
        // sigue existiendo y activo) o, si no, el primero de la lista.
        if (!this.form.controls.selectedRole.value && r.length > 0) {
          this.form.controls.selectedRole.setValue(remembered && r.includes(remembered.role) ? remembered.role : r[0]);
        }
      },
      error: () => this.roles.set([]),
    });
  }

  ngAfterViewInit(): void {
    void this.captcha.attach(this.captchaBox().nativeElement).catch(() => undefined);
  }

  ngOnDestroy(): void {
    this.captcha.detach();
  }

  protected async submit(): Promise<void> {
    if (this.form.invalid || this.loading()) {
      this.form.markAllAsTouched();
      return;
    }
    this.loading.set(true);
    this.notice.set(null);
    this.canResend.set(false);
    const v = this.form.getRawValue();
    const email = v.email.trim();
    // Token del captcha (null si el proyecto no usa captcha). Si no se pudo
    // obtener (script bloqueado o desafío sin resolver), no se envía el login.
    let captchaToken: string | null;
    try {
      captchaToken = await this.captcha.token();
    } catch {
      this.loading.set(false);
      this.notice.set({ kind: 'danger', text: 'No pudimos confirmar que eres una persona. Recarga la página e inténtalo de nuevo.' });
      return;
    }
    this.auth.login({ ...v, email }, captchaToken).subscribe({
      next: () => {
        if (v.rememberMe) {
          saveRememberedLogin({ email, role: v.selectedRole });
        } else {
          forgetRememberedLogin();
        }
        void this.router.navigateByUrl(this.returnUrl);
      },
      error: (err: unknown) => {
        const e = toApiError(err);
        this.loading.set(false);
        if (e.code === 'ROLE_NOT_ASSIGNED') {
          // El error es del rol elegido: se muestra en su campo.
          this.form.controls.selectedRole.setErrors({ server: e.message });
          this.form.controls.selectedRole.markAsTouched();
        } else if (!applyServerErrors(this.form, e.validationErrors)) {
          this.notice.set({ kind: 'danger', text: e.message });
        }
        this.canResend.set(e.code === 'EMAIL_NOT_VERIFIED');
        if (e.code === 'INVALID_CREDENTIALS') this.form.controls.password.reset();
      },
    });
  }

  protected resendVerification(): void {
    this.resending.set(true);
    this.account.resendVerification(this.form.controls.email.value.trim()).subscribe({
      next: (message) => {
        this.resending.set(false);
        this.canResend.set(false);
        this.notice.set({ kind: 'info', text: message });
      },
      error: (err: unknown) => {
        this.resending.set(false);
        this.notice.set({ kind: 'danger', text: toApiError(err).message });
      },
    });
  }

  protected showError(name: 'email' | 'password' | 'selectedRole'): boolean {
    const c = this.form.controls[name];
    return c.invalid && c.touched;
  }
}
