import { ChangeDetectionStrategy, Component, OnInit, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';

import { ApiError, toApiError } from '../../../core/http/api-error';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { applyServerErrors } from '../../../shared/forms/validators';
import { PageHeader } from '../../../shared/ui/page-header';
import { ToastService } from '../../../shared/ui/toast';
import { PermissionsService } from '../../permissions/permissions.service';
import { Permission } from '../../permissions/permissions.models';
import { PermissionSelector } from '../permission-selector/permission-selector';
import { RolesService } from '../roles.service';
import { normalizeRoleName } from '../role-rules';

/** Mismo formato que el backend (roles.NormalizeName). */
const NAME_PATTERN = /^[A-Za-zÑñ][A-Za-zÑñ0-9_ ]*$/;
/** Errores de la API que pertenecen al campo de nombre. */
const NAME_CODES = new Set(['ROLE_NAME_TAKEN', 'ROLE_NAME_IN_TRASH']);
const ADMIN_ROLE = 'ADMIN';

/**
 * Alta de un rol (GET /roles/new). Nace activo.
 *
 * Anti-escalada: sin ADMIN activo solo se conceden permisos propios (el
 * selector bloquea los demás; la API lo vuelve a revisar). La edición vive
 * aparte, en role-edit (una pantalla por acción del CRUD).
 */
@Component({
  selector: 'app-role-create',
  imports: [ReactiveFormsModule, RouterLink, PageHeader, PermissionSelector],
  templateUrl: './role-create.html',
  styleUrl: './role-create.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoleCreate implements OnInit {
  private readonly api = inject(RolesService);
  private readonly permissionsApi = inject(PermissionsService);
  private readonly router = inject(Router);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);

  protected readonly form = new FormGroup({
    name: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, Validators.minLength(3), Validators.maxLength(50), Validators.pattern(NAME_PATTERN)],
    }),
    description: new FormControl('', { nonNullable: true, validators: [Validators.maxLength(255)] }),
    permissionIds: new FormControl<number[]>([], { nonNullable: true, validators: [Validators.required] }),
  });

  protected readonly catalog = signal<Permission[]>([]);
  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly error = signal<string | null>(null);

  /** Valor actual del selector como signal (el selector no es un control de formulario). */
  protected readonly selected = toSignal(this.form.controls.permissionIds.valueChanges, { initialValue: [] as number[] });
  /** Un rol nuevo no tiene permisos previos que conservar. */
  protected readonly original: number[] = [];
  protected readonly namePreview = toSignal(this.form.controls.name.valueChanges, { initialValue: '' });
  protected readonly normalized = computed(() => normalizeRoleName(this.namePreview()));

  /** null = puede conceder todo (entró con ADMIN). */
  protected readonly grantable = computed<ReadonlySet<string> | null>(() => {
    const me = this.currentUser.user();
    return !me || me.activeRole === ADMIN_ROLE ? null : new Set(me.activePermissions);
  });

  ngOnInit(): void {
    this.permissionsApi.all().subscribe({
      next: (catalog) => {
        this.catalog.set(catalog);
        this.loading.set(false);
      },
      error: (err: unknown) => {
        this.loadError.set(toApiError(err));
        this.loading.set(false);
      },
    });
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

    this.api
      .create({ name: v.name.trim(), description: v.description.trim() || null, permissionIds: v.permissionIds })
      .subscribe({
        next: (r) => {
          this.toast.success(`Rol ${r.name} creado.`);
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
}
