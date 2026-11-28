import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { debounceTime, distinctUntilChanged, filter, switchMap } from 'rxjs';

import { toApiError } from '../../../core/http/api-error';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { HasPermission } from '../../../core/auth/has-permission.directive';
import { liveQuery, liveQueryOnce } from '../../../shared/data/live-query';
import { DEFAULT_PAGE_SIZE } from '../../../shared/data/page';
import { Avatar } from '../../../shared/ui/avatar';
import { ConfirmService } from '../../../shared/ui/confirm-dialog';
import { PageHeader } from '../../../shared/ui/page-header';
import { Pagination } from '../../../shared/ui/pagination';
import { ToastService } from '../../../shared/ui/toast';
import { SELF_DELETE } from '../users-rules';
import { UsersService } from '../users.service';
import { User, UserQuery, UserSortBy } from '../users.models';

const SORTABLE: UserSortBy[] = ['id', 'firstName', 'lastName', 'email', 'createdAt'];

@Component({
  selector: 'app-user-index',
  imports: [RouterLink, DatePipe, PageHeader, Pagination, Avatar, HasPermission],
  templateUrl: './user-index.html',
  styleUrl: './user-index.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserIndex {
  private readonly api = inject(UsersService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly confirm = inject(ConfirmService);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);

  /**
   * Los filtros viven en la URL (?search=...&page=2): recargar, volver atrás
   * o compartir el enlace conserva la misma vista.
   */
  protected readonly query = signal<UserQuery>(this.fromUrl());
  protected readonly users = liveQuery(this.query, (q) => this.api.list(q));
  protected readonly roles = liveQueryOnce(() => this.api.roles(), 60_000);
  protected readonly search = signal(this.query().search);
  protected readonly busyId = signal<number | null>(null);
  protected readonly myId = computed(() => this.currentUser.user()?.id);
  protected readonly SELF_DELETE = SELF_DELETE;
  protected readonly canSeeTrash = computed(() => this.currentUser.has('users.restore'));

  constructor() {
    // La búsqueda espera a que el usuario deje de escribir (300 ms) antes de consultar.
    toObservable(this.search)
      .pipe(
        debounceTime(300),
        distinctUntilChanged(),
        filter((s) => s !== this.query().search),
        takeUntilDestroyed(),
      )
      .subscribe((search) => this.patch({ search }));
  }

  protected patch(changes: Partial<UserQuery>): void {
    // Cualquier cambio que no sea de página vuelve a la primera página.
    const page = 'page' in changes ? changes.page! : 0;
    this.query.update((q) => ({ ...q, ...changes, page }));
    void this.router.navigate([], { queryParams: this.toUrl(this.query()), replaceUrl: true });
  }

  protected sort(by: UserSortBy): void {
    const q = this.query();
    const sortDirection = q.sortBy === by && q.sortDirection === 'asc' ? 'desc' : 'asc';
    this.patch({ sortBy: by, sortDirection });
  }

  protected ariaSort(by: UserSortBy): 'ascending' | 'descending' | 'none' {
    const q = this.query();
    return q.sortBy !== by ? 'none' : q.sortDirection === 'asc' ? 'ascending' : 'descending';
  }

  protected sortIcon(by: UserSortBy): string {
    const q = this.query();
    if (q.sortBy !== by) return 'fa-sort text-muted';
    return q.sortDirection === 'asc' ? 'fa-sort-up' : 'fa-sort-down';
  }

  protected boolFilter(value: string): boolean | null {
    return value === '' ? null : value === 'true';
  }

  protected remove(u: User): void {
    this.confirm
      .ask({
        title: 'Eliminar usuario',
        message: `${u.fullName} irá a la papelera y no podrá iniciar sesión. Podrás restaurarlo después.`,
        confirmText: 'Eliminar',
        kind: 'delete',
        icon: 'fa-solid fa-trash',
      })
      .pipe(
        filter(Boolean),
        switchMap(() => {
          this.busyId.set(u.id);
          return this.api.delete(u.id);
        }),
      )
      .subscribe({
        next: () => this.done(`${u.fullName} fue enviado a la papelera.`),
        error: (err: unknown) => this.failed(err),
      });
  }

  protected restore(u: User): void {
    this.confirm
      .ask({
        title: 'Restaurar usuario',
        message: `${u.fullName} volverá a la lista de usuarios.`,
        confirmText: 'Restaurar',
        kind: 'create',
        icon: 'fa-solid fa-trash-arrow-up',
      })
      .pipe(
        filter(Boolean),
        switchMap(() => {
          this.busyId.set(u.id);
          return this.api.restore(u.id);
        }),
      )
      .subscribe({
        next: () => this.done(`${u.fullName} fue restaurado.`),
        error: (err: unknown) => this.failed(err),
      });
  }

  private done(message: string): void {
    this.busyId.set(null);
    this.toast.success(message);
    this.users.reload();
  }

  private failed(err: unknown): void {
    this.busyId.set(null);
    this.toast.error(toApiError(err).message);
    this.users.reload();
  }

  private fromUrl(): UserQuery {
    const p = this.route.snapshot.queryParamMap;
    const bool = (k: string) => (p.get(k) === 'true' ? true : p.get(k) === 'false' ? false : null);
    const int = (k: string, def: number) => {
      const n = Number(p.get(k));
      return Number.isInteger(n) && n >= 0 && p.has(k) ? n : def;
    };
    const sortBy = p.get('sortBy') as UserSortBy;
    return {
      search: p.get('search') ?? '',
      status: bool('status'),
      emailVerified: bool('emailVerified'),
      roleId: int('roleId', 0) || null,
      sortBy: SORTABLE.includes(sortBy) ? sortBy : 'createdAt',
      sortDirection: p.get('sortDirection') === 'asc' ? 'asc' : 'desc',
      page: int('page', 0),
      size: [10, 20, 50, 100].includes(int('size', 0)) ? int('size', 0) : DEFAULT_PAGE_SIZE,
      deleted: p.get('deleted') === 'true',
    };
  }

  /** Solo lo que difiere del valor por defecto, para URLs cortas. */
  private toUrl(q: UserQuery): Record<string, string | number | boolean | null> {
    return {
      search: q.search || null,
      status: q.status,
      emailVerified: q.emailVerified,
      roleId: q.roleId,
      sortBy: q.sortBy === 'createdAt' ? null : q.sortBy,
      sortDirection: q.sortDirection === 'desc' ? null : q.sortDirection,
      page: q.page || null,
      size: q.size === DEFAULT_PAGE_SIZE ? null : q.size,
      deleted: q.deleted || null,
    };
  }
}
