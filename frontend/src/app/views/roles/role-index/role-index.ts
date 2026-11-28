import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged, filter, switchMap } from 'rxjs';

import { toApiError } from '../../../core/http/api-error';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { HasPermission } from '../../../core/auth/has-permission.directive';
import { liveQuery } from '../../../shared/data/live-query';
import { PAGE_SIZES } from '../../../shared/data/page';
import { ConfirmService } from '../../../shared/ui/confirm-dialog';
import { PageHeader } from '../../../shared/ui/page-header';
import { Pagination } from '../../../shared/ui/pagination';
import { ToastService } from '../../../shared/ui/toast';
import { RolesService } from '../roles.service';
import { Role, RoleQuery } from '../roles.models';
import { canDeleteRole, canEditRole, deleteBlockedReason, editBlockedReason } from '../role-rules';

/** 10 por página por defecto, como la tabla de usuarios. */
const ROLES_PAGE_SIZE = 10;

/**
 * Lista de roles con papelera. Mismo patrón que la de usuarios: filtros en la
 * URL, refresco silencioso cada 5 s, confirmación antes de eliminar o
 * restaurar, N.° = id con orden ascendente que un clic invierte, y sin
 * enlaces en las celdas (solo los botones de Acciones navegan).
 */
@Component({
  selector: 'app-role-index',
  imports: [RouterLink, DatePipe, PageHeader, Pagination, HasPermission],
  templateUrl: './role-index.html',
  styleUrl: './role-index.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoleIndex {
  private readonly api = inject(RolesService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly confirm = inject(ConfirmService);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);

  protected readonly query = signal<RoleQuery>(this.fromUrl());
  protected readonly roles = liveQuery(this.query, (q) => this.api.list(q));
  protected readonly search = signal(this.query().search);
  protected readonly busyId = signal<number | null>(null);
  protected readonly canSeeTrash = computed(() => this.currentUser.has('roles.restore'));
  protected readonly canEdit = computed(() => this.currentUser.has('roles.update'));
  protected readonly canDelete = computed(() => this.currentUser.has('roles.delete'));

  protected readonly editable = (r: Role) => canEditRole(r, this.currentUser.activeRole());
  protected readonly deletable = canDeleteRole;
  protected readonly blockedReason = deleteBlockedReason;
  protected readonly editReason = (r: Role) => editBlockedReason(r, this.currentUser.activeRole());

  constructor() {
    toObservable(this.search)
      .pipe(
        debounceTime(300),
        distinctUntilChanged(),
        filter((s) => s !== this.query().search),
        takeUntilDestroyed(),
      )
      .subscribe((search) => this.patch({ search }));
  }

  protected patch(changes: Partial<RoleQuery>): void {
    const page = 'page' in changes ? changes.page! : 0;
    this.query.update((q) => ({ ...q, ...changes, page }));
    void this.router.navigate([], { queryParams: this.toUrl(this.query()), replaceUrl: true });
  }

  /** Clic en "N.°": invierte el orden por id (y vuelve a la primera página). */
  protected toggleOrder(): void {
    this.patch({ sortDirection: this.query().sortDirection === 'asc' ? 'desc' : 'asc' });
  }

  protected statusFilter(value: string): boolean | null {
    return value === '' ? null : value === 'true';
  }

  protected remove(r: Role): void {
    this.confirm
      .ask({
        title: 'Eliminar rol',
        message: `El rol ${r.name} irá a la papelera. Podrás restaurarlo después.`,
        confirmText: 'Eliminar',
        kind: 'delete',
        icon: 'fa-solid fa-trash',
      })
      .pipe(
        filter(Boolean),
        switchMap(() => {
          this.busyId.set(r.id);
          return this.api.delete(r.id);
        }),
      )
      .subscribe({
        next: () => this.done(`El rol ${r.name} fue enviado a la papelera.`),
        error: (err: unknown) => this.failed(err),
      });
  }

  protected restore(r: Role): void {
    this.confirm
      .ask({
        title: 'Restaurar rol',
        message: `El rol ${r.name} volverá a estar disponible para asignarse.`,
        confirmText: 'Restaurar',
        kind: 'create',
        icon: 'fa-solid fa-trash-arrow-up',
      })
      .pipe(
        filter(Boolean),
        switchMap(() => {
          this.busyId.set(r.id);
          return this.api.restore(r.id);
        }),
      )
      .subscribe({
        next: () => this.done(`El rol ${r.name} fue restaurado.`),
        error: (err: unknown) => this.failed(err),
      });
  }

  private done(message: string): void {
    this.busyId.set(null);
    this.toast.success(message);
    this.roles.reload();
  }

  private failed(err: unknown): void {
    this.busyId.set(null);
    this.toast.error(toApiError(err).message);
    this.roles.reload();
  }

  private fromUrl(): RoleQuery {
    const p = this.route.snapshot.queryParamMap;
    const int = (k: string, def: number) => {
      const n = Number(p.get(k));
      return p.has(k) && Number.isInteger(n) && n >= 0 ? n : def;
    };
    const size = int('size', ROLES_PAGE_SIZE);
    return {
      search: p.get('search') ?? '',
      status: p.get('status') === 'true' ? true : p.get('status') === 'false' ? false : null,
      sortDirection: p.get('sortDirection') === 'desc' ? 'desc' : 'asc',
      page: int('page', 0),
      size: (PAGE_SIZES as readonly number[]).includes(size) ? size : ROLES_PAGE_SIZE,
      deleted: p.get('deleted') === 'true',
    };
  }

  private toUrl(q: RoleQuery): Record<string, string | number | boolean | null> {
    return {
      search: q.search || null,
      status: q.deleted ? null : q.status,
      sortDirection: q.sortDirection === 'asc' ? null : q.sortDirection,
      page: q.page || null,
      size: q.size === ROLES_PAGE_SIZE ? null : q.size,
      deleted: q.deleted || null,
    };
  }
}
