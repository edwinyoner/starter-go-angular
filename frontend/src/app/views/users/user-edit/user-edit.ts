import { ChangeDetectionStrategy, Component, OnInit, computed, inject, input, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';

import { ApiError, toApiError } from '../../../core/http/api-error';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { applyServerErrors } from '../../../shared/forms/validators';
import { PageHeader } from '../../../shared/ui/page-header';
import { ToastService } from '../../../shared/ui/toast';
import { UsersService } from '../users.service';
import { RoleOption, UpdateUser, User } from '../users.models';

/** Mismo formato que el backend: celular de Perú, 9 dígitos que empiezan por 9. */
const PHONE_PATTERN = /^9\d{8}$/;
/** Errores de la API que pertenecen al campo de correo. */
const EMAIL_CODES = new Set(['EMAIL_TAKEN', 'EMAIL_IN_TRASH']);

/**
 * Edición de un usuario (GET /users/:id/edit).
 *
 *   - Solo viajan los campos que cambiaron. Así editar el nombre de uno mismo
 *     no choca con la regla "nadie cambia su propio estado o roles".
 *   - Editándose a sí mismo, correo, estado y roles quedan bloqueados con una
 *     explicación, en lugar de dejar que la API lo rechace después.
 *   - La contraseña no se edita aquí: se envía con "Enviar credenciales"
 *     desde la ficha del usuario.
 */
@Component({
  selector: 'app-user-edit',
  imports: [ReactiveFormsModule, RouterLink, PageHeader],
  templateUrl: './user-edit.html',
  styleUrl: './user-edit.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserEdit implements OnInit {
  private readonly api = inject(UsersService);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);

  /** :id de la ruta. */
  readonly id = input.required<string>();

  protected readonly isSelf = computed(() => Number(this.id()) === this.currentUser.user()?.id);

  protected readonly form = new FormGroup({
    firstName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.maxLength(100)] }),
    lastName: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.maxLength(100)] }),
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email, Validators.maxLength(255)] }),
    phoneNumber: new FormControl('', { nonNullable: true, validators: [Validators.pattern(PHONE_PATTERN)] }),
    roles: new FormControl<string[]>([], { nonNullable: true, validators: [Validators.required] }),
    status: new FormControl(false, { nonNullable: true }),
  });

  protected readonly roles = signal<RoleOption[]>([]);
  protected readonly user = signal<User | null>(null);
  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly error = signal<string | null>(null);

  ngOnInit(): void {
    this.api.roles().subscribe({
      next: (r) => this.roles.set(r),
      error: (err: unknown) => this.loadError.set(toApiError(err)),
    });

    this.api.get(Number(this.id())).subscribe({
      next: (u) => {
        this.user.set(u);
        this.form.patchValue({
          firstName: u.firstName,
          lastName: u.lastName,
          email: u.email,
          phoneNumber: u.phoneNumber ?? '',
          roles: u.roles.map((r) => r.name),
          status: u.status,
        });
        if (this.isSelf()) {
          this.form.controls.email.disable();
          this.form.controls.roles.disable();
          this.form.controls.status.disable();
        }
        this.loading.set(false);
      },
      error: (err: unknown) => {
        this.loadError.set(toApiError(err));
        this.loading.set(false);
      },
    });
  }

  protected toggleRole(name: string, checked: boolean): void {
    const c = this.form.controls.roles;
    c.setValue(checked ? [...c.value, name] : c.value.filter((r) => r !== name));
    c.markAsDirty();
    c.markAsTouched();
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

    this.api.update(Number(this.id()), this.changes()).subscribe({
      next: (u) => {
        this.toast.success('Usuario actualizado.');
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

  /** Solo los campos modificados (PUT parcial). */
  private changes(): UpdateUser {
    const c = this.form.controls;
    const out: UpdateUser = {};
    if (c.firstName.dirty) out.firstName = c.firstName.value.trim();
    if (c.lastName.dirty) out.lastName = c.lastName.value.trim();
    if (c.email.dirty && c.email.enabled) out.email = c.email.value.trim();
    // Cadena vacía = quitar el teléfono (la API lo guarda como nulo).
    if (c.phoneNumber.dirty) out.phoneNumber = c.phoneNumber.value.trim();
    if (c.roles.dirty && c.roles.enabled) out.roles = c.roles.value;
    if (c.status.dirty && c.status.enabled) out.status = c.status.value;
    return out;
  }
}
