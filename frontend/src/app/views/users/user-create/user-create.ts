import { ChangeDetectionStrategy, Component, OnInit, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { EMPTY, catchError, of, switchMap } from 'rxjs';

import { CurrentUserService } from '../../../core/auth/current-user.service';
import { BrandService } from '../../../core/config/brand.service';
import { ApiError, toApiError } from '../../../core/http/api-error';
import { DigitsOnly } from '../../../shared/forms/digits-only';
import { applyServerErrors } from '../../../shared/forms/validators';
import { generatePassword } from '../../../shared/forms/password';
import { PageHeader } from '../../../shared/ui/page-header';
import { ToastService } from '../../../shared/ui/toast';
import { UsersService } from '../users.service';
import { RoleOption } from '../users.models';

/** Mismo formato que el backend: celular de Perú, 9 dígitos que empiezan por 9. */
const PHONE_PATTERN = /^9\d{8}$/;
/** Errores de la API que pertenecen al campo de correo. */
const EMAIL_CODES = new Set(['EMAIL_TAKEN', 'EMAIL_IN_TRASH']);

/**
 * Alta de un usuario (GET /users/new), en dos tarjetas:
 *
 *   - Datos del usuario: nombres, apellidos, correo, celular y roles.
 *   - Acceso y credenciales: la contraseña se genera sola (crypto) y NUNCA se
 *     muestra: ni el administrador la conoce, solo llega al correo del
 *     usuario. Debajo, una vista previa en vivo del correo de bienvenida.
 *
 * Al guardar: POST /users y, si "Enviar credenciales" está marcado, POST
 * /users/:id/resend-credentials con esa misma contraseña (pide users.update).
 * Si el correo falla, el usuario igual queda creado (inactivo y sin
 * verificar) y desde Editar se le pueden reenviar. Al terminar vuelve a la
 * lista con un aviso de éxito.
 */
@Component({
  selector: 'app-user-create',
  imports: [ReactiveFormsModule, RouterLink, PageHeader, DigitsOnly],
  templateUrl: './user-create.html',
  styleUrl: './user-create.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserCreate implements OnInit {
  private readonly api = inject(UsersService);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);
  protected readonly brand = inject(BrandService).brand;

  protected readonly form = new FormGroup({
    firstName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.maxLength(100)] }),
    lastName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.maxLength(100)] }),
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email, Validators.maxLength(255)] }),
    phoneNumber: new FormControl('', { nonNullable: true, validators: [Validators.pattern(PHONE_PATTERN)] }),
    roles: new FormControl<string[]>([], { nonNullable: true, validators: [Validators.required] }),
  });
  /** Los valores del formulario como signal, para la vista previa del correo. */
  private readonly values = toSignal(this.form.valueChanges, { initialValue: this.form.getRawValue() });

  /** La contraseña vive solo en memoria: nunca se pinta en la pantalla. */
  private readonly password = signal(generatePassword());
  /** Cuántas veces se generó (para animar el candado al regenerar). */
  protected readonly generation = signal(0);
  /** Requisitos de la política, comprobados sobre la contraseña real. */
  protected readonly checks = computed(() => {
    const p = this.password();
    return [
      { label: `${p.length} caracteres`, ok: p.length >= 8 },
      { label: 'Mayúsculas', ok: /[A-Z]/.test(p) },
      { label: 'Minúsculas', ok: /[a-z]/.test(p) },
      { label: 'Números', ok: /\d/.test(p) },
      { label: 'Símbolos', ok: /[@$!%*?&]/.test(p) },
    ];
  });
  protected readonly mask = computed(() => '•'.repeat(this.password().length));

  /** Enviar las credenciales justo después de crear (pide users.update). */
  protected readonly canSend = computed(() => this.currentUser.has('users.update'));
  protected readonly send = signal(true);
  protected readonly willSend = computed(() => this.send() && this.canSend());

  protected readonly roles = signal<RoleOption[]>([]);
  protected readonly saving = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly error = signal<string | null>(null);

  /** Vista previa del correo de bienvenida (mismo texto que notify.WelcomeWithCredentials). */
  protected readonly preview = computed(() => {
    const v = this.values();
    const name = [v.firstName, v.lastName].map((s) => (s ?? '').trim()).filter(Boolean).join(' ');
    return {
      to: (v.email ?? '').trim() || 'correo del usuario',
      greeting: `Hola, ${name || 'nombre del usuario'}:`,
      roles: v.roles ?? [],
    };
  });

  ngOnInit(): void {
    this.api.roles().subscribe({
      next: (r) => this.roles.set(r),
      error: (err: unknown) => this.loadError.set(toApiError(err)),
    });
  }

  protected toggleRole(name: string, checked: boolean): void {
    const c = this.form.controls.roles;
    c.setValue(checked ? [...c.value, name] : c.value.filter((r) => r !== name));
    c.markAsDirty();
    c.markAsTouched();
  }

  protected regenerate(): void {
    this.password.set(generatePassword());
    this.generation.update((n) => n + 1);
  }

  protected invalid(name: keyof typeof this.form.controls): boolean {
    const c = this.form.controls[name];
    return c.invalid && c.touched;
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    this.saving.set(true);
    this.error.set(null);
    const v = this.form.getRawValue();
    const password = this.password();
    const send = this.willSend();
    const createdName = `${v.firstName.trim()} ${v.lastName.trim()}`;

    this.api
      .create({
        firstName: v.firstName.trim(),
        lastName: v.lastName.trim(),
        email: v.email.trim(),
        password,
        phoneNumber: v.phoneNumber.trim() || null,
        roles: v.roles,
      })
      .pipe(
        switchMap((u) => {
          if (!send) return of('created');
          // Creado: si el correo falla, no se deshace el alta; se avisa.
          return this.api.resendCredentials(u.id, password).pipe(
            switchMap(() => of('sent')),
            catchError((err: unknown) => {
              this.toast.error(`Usuario creado, pero no se pudo enviar el correo: ${toApiError(err).message} Reenvíalo desde Editar.`);
              void this.router.navigate(['/users']);
              return EMPTY;
            }),
          );
        }),
      )
      .subscribe({
        next: (result) => {
          this.toast.success(
            result === 'sent'
              ? `Usuario ${createdName} creado. Las credenciales se enviaron a ${v.email.trim()}.`
              : `Usuario ${createdName} creado. Envíale las credenciales desde Editar para que active su cuenta.`,
          );
          // Tras guardar se vuelve a la lista; el aviso sobrevive a la navegación.
          void this.router.navigate(['/users']);
        },
        error: (err: unknown) => {
          const e = toApiError(err);
          this.saving.set(false);
          if (e.code && EMAIL_CODES.has(e.code)) {
            this.form.controls.email.setErrors({ server: e.message });
            this.form.controls.email.markAsTouched();
          } else if (!applyServerErrors(this.form, e.validationErrors)) {
            this.error.set(e.message);
          }
        },
      });
  }
}
