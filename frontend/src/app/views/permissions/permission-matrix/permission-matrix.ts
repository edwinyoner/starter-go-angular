import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { EMPTY } from 'rxjs';

import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQueryOnce } from '../../../shared/data/live-query';
import { PageHeader } from '../../../shared/ui/page-header';
import { RolesService } from '../../roles/roles.service';
import { Role } from '../../roles/roles.models';
import { PermissionGroup, actionLabel, groupByModule, matches, moduleInfo } from '../permission-groups';
import { PermissionsService } from '../permissions.service';
import { Permission } from '../permissions.models';

/**
 * Matriz de permisos: filas = permisos agrupados por módulo, columnas = roles
 * activos. Es de solo lectura (los permisos nacen en el seeder); para cambiar
 * qué tiene un rol se edita el rol.
 *
 *   - Las columnas de roles salen solo si se pueden leer los roles
 *     (roles.read o users.read, lo mismo que pide GET /roles/all). Sin eso,
 *     la vista queda como catálogo.
 *   - Los roles se refrescan solos cada 5 s; el catálogo no cambia mientras
 *     la API está arriba, así que se carga una vez.
 *   - Búsqueda y módulo quedan en la URL, como en las demás listas.
 */
@Component({
  selector: 'app-permission-matrix',
  imports: [RouterLink, PageHeader],
  templateUrl: './permission-matrix.html',
  styleUrl: './permission-matrix.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PermissionMatrix {
  private readonly permissionsApi = inject(PermissionsService);
  private readonly rolesApi = inject(RolesService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly currentUser = inject(CurrentUserService);

  protected readonly canSeeRoles = computed(() => this.currentUser.hasAny('roles.read', 'users.read'));
  protected readonly canOpenRole = computed(() => this.currentUser.has('roles.read'));

  protected readonly catalog = liveQueryOnce(() => this.permissionsApi.all(), 60_000);
  protected readonly roles = liveQueryOnce(() => (this.canSeeRoles() ? this.rolesApi.all() : EMPTY));

  protected readonly search = signal(this.route.snapshot.queryParamMap.get('search') ?? '');
  protected readonly module = signal(this.route.snapshot.queryParamMap.get('module') ?? '');

  protected readonly label = actionLabel;

  /** Módulos para el filtro, en el mismo orden que la matriz. */
  protected readonly modules = computed(() =>
    groupByModule(this.catalog.data() ?? []).map((g) => ({ value: g.module, label: g.label })),
  );

  protected readonly groups = computed<PermissionGroup[]>(() => {
    const m = this.module();
    const s = this.search();
    return groupByModule((this.catalog.data() ?? []).filter((p) => (!m || p.module === m) && matches(p, s)));
  });

  protected readonly total = computed(() => this.catalog.data()?.length ?? 0);
  protected readonly shown = computed(() => this.groups().reduce((n, g) => n + g.permissions.length, 0));
  protected readonly filtered = computed(() => !!this.search() || !!this.module());

  /** Columnas: roles activos con el conjunto de sus permisos, para marcar rápido. */
  protected readonly columns = computed(() =>
    (this.roles.data() ?? []).map((r) => ({ role: r, ids: new Set(r.permissions.map((p) => p.id)) })),
  );

  /** "Sin asignar": permisos que ningún rol activo tiene (salvo ADMIN, que tiene todos). */
  protected readonly unassigned = computed(() => {
    const cols = this.columns().filter((c) => !c.role.systemRole);
    if (!this.canSeeRoles() || !this.roles.data()) return null;
    return (this.catalog.data() ?? []).filter((p) => !cols.some((c) => c.ids.has(p.id))).length;
  });

  protected has(ids: Set<number>, p: Permission): boolean {
    return ids.has(p.id);
  }

  protected moduleLabel(module: string): string {
    return moduleInfo(module).label;
  }

  protected roleTitle(r: Role): string {
    return `${r.name}: ${r.permissions.length} de ${this.total()} permisos`;
  }

  protected setSearch(value: string): void {
    this.search.set(value);
    this.syncUrl();
  }

  protected setModule(value: string): void {
    this.module.set(value);
    this.syncUrl();
  }

  protected clear(): void {
    this.search.set('');
    this.module.set('');
    this.syncUrl();
  }

  private syncUrl(): void {
    void this.router.navigate([], {
      queryParams: { search: this.search() || null, module: this.module() || null },
      replaceUrl: true,
    });
  }
}
