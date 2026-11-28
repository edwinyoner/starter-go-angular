import { ChangeDetectionStrategy, Component, OnInit, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';

import { ApiError, toApiError } from '../../../core/http/api-error';
import { PASSWORD_POLICY_MESSAGE, applyServerErrors, passwordPolicy } from '../../../shared/forms/validators';
import { generatePassword } from '../../../shared/forms/password';
import { PageHeader } from '../../../shared/ui/page-header';
import { PasswordInput } from '../../../shared/ui/password-input';
import { ToastService } from '../../../shared/ui/toast';
import { UsersService } from '../users.service';
import { RoleOption } from '../users.models';

/** Mismo formato que el backend: celular de Perú, 9 dígitos que empiezan por 9. */
const PHONE_PATTERN = /^9\d{8}$/;
/** Errores de la API que pertenecen al campo de correo. */
const EMAIL_CODES = new Set(['EMAIL_TAKEN', 'EMAIL_IN_TRASH']);

/**
 * Alta de un usuario (GET /users/new).
 *
 * El usuario nace inactivo y sin verificar: después, desde su ficha, se le
 * envían las credenciales y el enlace de verificación que activa la cuenta.
 * La edición vive aparte, en user-edit (decisión del proyecto: una pantalla por
 * acción del CRUD).
 */
@Component({
  selector: 'app-user-create',
  imports: [ReactiveFormsModule, RouterLink, PageHeader, PasswordInput],
  templateUrl: './user-create.html',
  styleUrl: './user-create.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserCreate implements OnInit {
  private readonly api = inject(UsersService);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);

  protected readonly policy = PASSWORD_POLICY_MESSAGE;

  protected readonly form = new FormGroup({
    firstName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.maxLength(100)] }),
    lastName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.maxLength(100)] }),
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email, Validators.maxLength(255)] }),
    phoneNumber: new FormControl('', { nonNullable: true, validators: [Validators.pattern(PHONE_PATTERN)] }),
    password: new FormControl('', { nonNullable: true, validators: [Validators.required, passwordPolicy] }),
    roles: new FormControl<string[]>([], { nonNullable: true, validators: [Validators.required] }),
  });

  protected readonly roles = signal<RoleOption[]>([]);
  protected readonly saving = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly error = signal<string | null>(null);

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

  protected generate(): void {
    this.form.controls.password.setValue(generatePassword());
    this.form.controls.password.markAsTouched();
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

    this.api
      .create({
        firstName: v.firstName.trim(),
        lastName: v.lastName.trim(),
        email: v.email.trim(),
        password: v.password,
        phoneNumber: v.phoneNumber.trim() || null,
        roles: v.roles,
      })
      .subscribe({
        next: (u) => {
          this.toast.success('Usuario creado. Envíale las credenciales para que active su cuenta.');
          void this.router.navigate(['/users', u.id]);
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
