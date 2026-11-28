import { ChangeDetectionStrategy, Component, OnInit, computed, inject, input, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';

import { ApiError, toApiError } from '../../../core/http/api-error';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { DigitsOnly } from '../../../shared/forms/digits-only';
import { applyServerErrors } from '../../../shared/forms/validators';
import { Avatar } from '../../../shared/ui/avatar';
import { PageHeader } from '../../../shared/ui/page-header';
import { ToastService } from '../../../shared/ui/toast';
import { UsersService } from '../users.service';
import { RoleOption, UpdateUser, User } from '../users.models';

/** Mismo formato que el backend: celular de Perú, 9 dígitos que empiezan por 9. */
const PHONE_PATTERN = /^9\d{8}$/;
/** Errores de la API que pertenecen al campo de correo. */
const EMAIL_CODES = new Set(['EMAIL_TAKEN', 'EMAIL_IN_TRASH']);

/** Una fila del resumen "Cambios sin guardar". */
interface Change {
  label: string;
  from: string;
  to: string;
}

/** Lo que pasará al guardar (mismas reglas que users.Service.afterUpdate). */
interface Effect {
  icon: string;
  text: string;
  tone: 'warn' | 'info';
}

/**
 * Edición de un usuario (GET /users/:id/edit), en dos tarjetas como el alta:
 *
 *   - Datos del usuario: nombres, apellidos, correo, celular y roles.
 *   - Estado y cambios: interruptor de cuenta activa, el resumen en vivo de
 *     lo modificado (antes → después) y lo que pasará al guardar (sesiones que
 *     se cierran, correos que se envían).
 *
 * Solo viajan los campos que cambiaron: así editar el nombre de uno mismo no
 * choca con la regla "nadie cambia su propio estado o roles". Editándose a sí
 * mismo, correo, estado y roles quedan bloqueados con una explicación.
 * La contraseña no se edita aquí: se envía con "Enviar credenciales".
 */
@Component({
  selector: 'app-user-edit',
  imports: [ReactiveFormsModule, RouterLink, PageHeader, Avatar, DigitsOnly],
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
  /** Valores en vivo (incluye los campos bloqueados) para el resumen de cambios. */
  private readonly values = toSignal(this.form.valueChanges, { initialValue: this.form.value });

  protected readonly roles = signal<RoleOption[]>([]);
  protected readonly user = signal<User | null>(null);
  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly error = signal<string | null>(null);

  /** Antes → después de cada campo modificado. */
  protected readonly changes = computed<Change[]>(() => {
    this.values();
    const u = this.user();
    if (!u) return [];
    const v = this.form.getRawValue();
    const out: Change[] = [];
    const text = (label: string, from: string, to: string) => {
      if (from.trim() !== to.trim()) out.push({ label, from: from.trim() || 'Sin registrar', to: to.trim() || 'Sin registrar' });
    };
    text('Nombres', u.firstName, v.firstName);
    text('Apellidos', u.lastName, v.lastName);
    text('Correo', u.email, v.email);
    text('Celular', u.phoneNumber ?? '', v.phoneNumber);
    const before = u.roles.map((r) => r.name);
    if (before.length !== v.roles.length || before.some((r) => !v.roles.includes(r))) {
      out.push({ label: 'Roles', from: before.join(', ') || 'Ninguno', to: v.roles.join(', ') || 'Ninguno' });
    }
    if (u.status !== v.status) out.push({ label: 'Estado', from: u.status ? 'Activo' : 'Inactivo', to: v.status ? 'Activo' : 'Inactivo' });
    return out;
  });

  /** Lo que hará la API después de guardar, según lo que cambió. */
  protected readonly effects = computed<Effect[]>(() => {
    const u = this.user();
    const changed = new Set(this.changes().map((c) => c.label));
    if (!u) return [];
    const v = this.form.getRawValue();
    const out: Effect[] = [];
    const deactivated = changed.has('Estado') && !v.status;
    if (changed.has('Correo')) {
      out.push({ icon: 'fa-envelope', tone: 'warn', text: 'El correo nuevo quedará sin verificar: se le enviará el enlace y se avisará a la dirección anterior.' });
    }
    if (deactivated) {
      out.push({ icon: 'fa-ban', tone: 'warn', text: 'No podrá iniciar sesión y recibirá un aviso por correo.' });
    } else if (changed.has('Estado')) {
      out.push({
        icon: 'fa-circle-check',
        tone: 'info',
        text: u.emailVerified ? 'Podrá iniciar sesión y recibirá un aviso por correo.' : 'Podrá entrar cuando verifique su correo.',
      });
    }
    if (changed.has('Correo') || deactivated) {
      out.push({ icon: 'fa-right-from-bracket', tone: 'warn', text: 'Se cerrarán sus sesiones abiertas al instante.' });
    }
    if (changed.has('Roles') && !deactivated) {
      out.push({ icon: 'fa-shield-halved', tone: 'info', text: 'Recibirá un correo con sus roles nuevos. Si estaba usando un rol que le quitas, su sesión se cerrará.' });
    }
    return out;
  });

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

  protected setStatus(on: boolean): void {
    const c = this.form.controls.status;
    c.setValue(on);
    c.markAsDirty();
  }

  /** Deshacer: el formulario vuelve a los datos guardados. */
  protected reset(): void {
    const u = this.user();
    if (!u) return;
    this.form.reset({
      firstName: u.firstName,
      lastName: u.lastName,
      email: u.email,
      phoneNumber: u.phoneNumber ?? '',
      roles: u.roles.map((r) => r.name),
      status: u.status,
    });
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
    if (!this.changes().length) return;
    this.saving.set(true);
    this.error.set(null);

    this.api.update(Number(this.id()), this.payload()).subscribe({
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
  private payload(): UpdateUser {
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
