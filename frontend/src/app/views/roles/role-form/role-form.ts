import { ChangeDetectionStrategy, Component, OnInit, computed, inject, input, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { forkJoin, of } from 'rxjs';

import { ApiError, toApiError } from '../../../core/api/api-error';
import { AuthService } from '../../../core/auth/auth.service';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { applyServerErrors } from '../../../shared/forms/validators';
import { PageHeader } from '../../../shared/ui/page-header';
import { ToastService } from '../../../shared/ui/toast';
import { Permission, PermissionsApi } from '../../permissions/permissions.api';
import { PermissionSelector } from '../permission-selector/permission-selector';
import { Role, RolesApi, UpdateRole, normalizeRoleName } from '../roles.api';
import { deactivateBlockedReason } from '../role-rules';

/** Mismo formato que el backend (roles.NormalizeName). */
const NAME_PATTERN = /^[A-Za-zÑñ][A-Za-zÑñ0-9_ ]*$/;
/** Errores de la API que pertenecen al campo de nombre. */
const NAME_CODES = new Set(['ROLE_NAME_TAKEN', 'ROLE_NAME_IN_TRASH']);
const ADMIN_ROLE = 'ADMIN';

/**
 * Alta y edición de roles (un solo formulario).
 *
 *   - Rol del sistema (ADMIN): nombre y descripción bloqueados; sus permisos
 *     tampoco se editan porque el seeder le concede siempre todos.
 *   - El estado no se puede apagar si el rol tiene usuarios: se explica aquí
 *     en lugar de esperar el 409 de la API.
 *   - Edición: solo viajan los campos que cambiaron.
 *   - Anti-escalada: sin ADMIN activo solo se conceden permisos propios (el
 *     selector bloquea los demás; la API lo vuelve a revisar).
 */
@Component({
  selector: 'app-role-form',
  imports: [ReactiveFormsModule, RouterLink, PageHeader, PermissionSelector],
  templateUrl: './role-form.html',
  styleUrl: './role-form.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoleForm implements OnInit {
  private readonly api = inject(RolesApi);
  private readonly permissionsApi = inject(PermissionsApi);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);
  private readonly auth = inject(AuthService);
  private readonly currentUser = inject(CurrentUserService);

  /** :id de la ruta. Vacío = alta. */
  readonly id = input<string>();

  protected readonly isEdit = computed(() => !!this.id());

  protected readonly form = new FormGroup({
    name: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, Validators.minLength(3), Validators.maxLength(50), Validators.pattern(NAME_PATTERN)],
    }),
    description: new FormControl('', { nonNullable: true, validators: [Validators.maxLength(255)] }),
    status: new FormControl(true, { nonNullable: true }),
    permissionIds: new FormControl<number[]>([], { nonNullable: true, validators: [Validators.required] }),
  });

  protected readonly catalog = signal<Permission[]>([]);
  protected readonly role = signal<Role | null>(null);
  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly error = signal<string | null>(null);

  /** Valor actual del selector como signal (el selector no es un control de formulario). */
  protected readonly selected = toSignal(this.form.controls.permissionIds.valueChanges, { initialValue: [] as number[] });
  protected readonly original = computed(() => this.role()?.permissions.map((p) => p.id) ?? []);
  protected readonly namePreview = toSignal(this.form.controls.name.valueChanges, { initialValue: '' });
  protected readonly normalized = computed(() => normalizeRoleName(this.namePreview()));

  /** null = puede conceder todo (entró con ADMIN). */
  protected readonly grantable = computed<ReadonlySet<string> | null>(() => {
    const me = this.currentUser.user();
    return !me || me.activeRole === ADMIN_ROLE ? null : new Set(me.activePermissions);
  });
  protected readonly permissionsLocked = computed(() => this.role()?.permissionsEditable === false);
  protected readonly statusBlocked = computed(() => {
    const r = this.role();
    // Solo importa si hoy está activo: activar siempre se puede.
    return r && r.status ? deactivateBlockedReason(r) : null;
  });

  ngOnInit(): void {
    const role$ = this.isEdit() ? this.api.get(Number(this.id())) : of(null);
    forkJoin([this.permissionsApi.all(), role$]).subscribe({
      next: ([catalog, role]) => {
        this.catalog.set(catalog);
        if (role) this.fill(role);
        this.loading.set(false);
      },
      error: (err: unknown) => {
        this.loadError.set(toApiError(err));
        this.loading.set(false);
      },
    });
  }

  private fill(r: Role): void {
    this.role.set(r);
    this.form.patchValue({
      name: r.name,
      description: r.description ?? '',
      status: r.status,
      permissionIds: r.permissions.map((p) => p.id),
    });
    if (r.systemRole) {
      this.form.controls.name.disable();
      this.form.controls.description.disable();
    }
    if (this.statusBlocked()) this.form.controls.status.disable();
    if (!r.permissionsEditable) this.form.controls.permissionIds.disable();
  }

  protected setPermissions(ids: number[]): void {
    const c = this.form.controls.permissionIds;
    c.setValue(ids);
    c.markAsDirty();
    c.markAsTouched();
  }

  protected invalid(name: keyof typeof this.form.controls): boolean {
    const c = this.form.controls[name];
    return c.invalid && c.touched;
  }

  protected nameError(): string {
    const e = this.form.controls.name.errors;
    if (e?.['server']) return e['server'];
    if (e?.['required']) return 'Ingresa el nombre del rol.';
    if (e?.['minlength'] || e?.['maxlength']) return 'Entre 3 y 50 caracteres.';
    return 'Solo letras sin tilde, números, espacios y guion bajo; empieza con una letra.';
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    this.saving.set(true);
    this.error.set(null);
    const v = this.form.getRawValue();

    const request = this.isEdit()
      ? this.api.update(Number(this.id()), this.changes())
      : this.api.create({ name: v.name.trim(), description: v.description.trim() || null, permissionIds: v.permissionIds });

    request.subscribe({
      next: (r) => {
        this.toast.success(this.isEdit() ? `Rol ${r.name} actualizado.` : `Rol ${r.name} creado.`);
        // Si cambié los permisos de mi propio rol activo, el menú se ajusta ya
        // (sin esperar a la sincronización de 10 s).
        if (r.name === this.currentUser.activeRole()) this.auth.loadMe().subscribe({ error: () => undefined });
        void this.router.navigate(['/roles', r.id]);
      },
      error: (err: unknown) => {
        const e = toApiError(err);
        this.saving.set(false);
        if (e.code && NAME_CODES.has(e.code)) {
          this.form.controls.name.setErrors({ server: e.message });
          this.form.controls.name.markAsTouched();
        } else if (!applyServerErrors(this.form, e.validationErrors)) {
          this.error.set(e.message);
        }
      },
    });
  }

  /** Solo los campos modificados (PUT parcial). */
  private changes(): UpdateRole {
    const c = this.form.controls;
    const out: UpdateRole = {};
    if (c.name.dirty && c.name.enabled) out.name = c.name.value.trim();
    // Cadena vacía = quitar la descripción (la API la guarda como nula).
    if (c.description.dirty && c.description.enabled) out.description = c.description.value.trim();
    if (c.status.dirty && c.status.enabled) out.status = c.status.value;
    if (c.permissionIds.enabled && !sameIds(c.permissionIds.value, this.original())) out.permissionIds = c.permissionIds.value;
    return out;
  }
}

function sameIds(a: number[], b: number[]): boolean {
  const set = new Set(a);
  return a.length === b.length && b.every((id) => set.has(id));
}
