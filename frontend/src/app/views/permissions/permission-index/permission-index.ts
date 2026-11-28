import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { EMPTY } from 'rxjs';

import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQueryOnce } from '../../../shared/data/live-query';
import { PageHeader } from '../../../shared/ui/page-header';
import { RolesService } from '../../roles/roles.service';
import { Role } from '../../roles/roles.models';
import { canEditRole } from '../../roles/role-rules';
import { PermissionGroup, actionLabel, actionOf, groupByModule, matches } from '../permission-groups';
import { PermissionsService } from '../permissions.service';
import { Permission } from '../permissions.models';

type View = 'module' | 'role';

/** Ícono y color de cada acción: los mismos colores que los botones del panel. */
const ACTIONS: Record<string, { icon: string; tone: string }> = {
  read: { icon: 'fa-solid fa-eye', tone: 'view' },
  create: { icon: 'fa-solid fa-plus', tone: 'create' },
  update: { icon: 'fa-solid fa-pen', tone: 'edit' },
  delete: { icon: 'fa-solid fa-trash', tone: 'delete' },
  restore: { icon: 'fa-solid fa-trash-arrow-up', tone: 'create' },
};
const OTHER_ACTION = { icon: 'fa-solid fa-key', tone: 'other' };

/**
 * Permisos (solo lectura): responde dos preguntas del usuario final.
 *
 *   - "Por módulo": ¿qué se puede hacer en cada parte del sistema y qué roles
 *     lo tienen? Una tarjeta por módulo; cada permiso con el ícono y el color
 *     de su acción (los mismos de los botones) y los roles que lo tienen.
 *   - "Por rol": ¿qué puede hacer este rol? Se elige un rol y se ve, módulo
 *     por módulo, qué tiene permitido y qué no, con su avance (4 de 13).
 *
 * Los permisos nacen en el seeder y no se editan aquí; para asignarlos se
 * edita un rol. Los roles solo se muestran si se pueden leer (roles.read o
 * users.read, lo mismo que pide GET /roles/all); sin eso queda el catálogo.
 * Vista, rol, búsqueda y módulo quedan en la URL. Orden por id ascendente.
 */
@Component({
  selector: 'app-permission-index',
  imports: [RouterLink, PageHeader],
  templateUrl: './permission-index.html',
  styleUrl: './permission-index.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PermissionIndex {
  private readonly permissionsApi = inject(PermissionsService);
  private readonly rolesApi = inject(RolesService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly currentUser = inject(CurrentUserService);

  protected readonly canSeeRoles = computed(() => this.currentUser.hasAny('roles.read', 'users.read'));
  protected readonly canOpenRoles = computed(() => this.currentUser.has('roles.read'));
  protected readonly canEditRoles = computed(() => this.currentUser.has('roles.update'));
  /** Los roles del sistema también se editan (sus permisos); ADMIN, solo con ADMIN activo. */
  protected readonly editable = (r: Role) => canEditRole(r, this.currentUser.activeRole());

  protected readonly catalog = liveQueryOnce(() => this.permissionsApi.all(), 60_000);
  protected readonly roles = liveQueryOnce(() => (this.canSeeRoles() ? this.rolesApi.all() : EMPTY));

  private readonly params = this.route.snapshot.queryParamMap;
  protected readonly view = signal<View>(this.params.get('view') === 'role' ? 'role' : 'module');
  protected readonly search = signal(this.params.get('search') ?? '');
  protected readonly module = signal(this.params.get('module') ?? '');
  private readonly roleParam = signal(Number(this.params.get('role')) || null);

  protected readonly label = actionLabel;

  /** Roles activos ordenados por id (ADMIN primero). */
  protected readonly roleList = computed(() => [...(this.roles.data() ?? [])].sort((a, b) => a.id - b.id));

  /** Rol elegido en "Por rol": el de la URL o, si no hay, el primero. */
  protected readonly selectedRole = computed<Role | null>(() => {
    const list = this.roleList();
    return list.find((r) => r.id === this.roleParam()) ?? list[0] ?? null;
  });
  private readonly selectedIds = computed(() => new Set(this.selectedRole()?.permissions.map((p) => p.id) ?? []));

  /** Módulos para el filtro. */
  protected readonly modules = computed(() =>
    groupByModule(this.catalog.data() ?? []).map((g) => ({ value: g.module, label: g.label })),
  );

  /** Permisos filtrados, agrupados por módulo y ordenados por id. */
  protected readonly groups = computed<PermissionGroup[]>(() => {
    const m = this.module();
    const s = this.search();
    const byId = (a: Permission, b: Permission) => a.id - b.id;
    return groupByModule((this.catalog.data() ?? []).filter((p) => (!m || p.module === m) && matches(p, s)))
      .map((g) => ({ ...g, permissions: [...g.permissions].sort(byId) }))
      .sort((a, b) => byId(a.permissions[0], b.permissions[0]));
  });

  protected readonly total = computed(() => this.catalog.data()?.length ?? 0);
  protected readonly shown = computed(() => this.groups().reduce((n, g) => n + g.permissions.length, 0));
  protected readonly filtered = computed(() => !!this.search() || !!this.module());

  /** Para cada permiso, los roles activos que lo tienen. */
  private readonly holders = computed(() => {
    const map = new Map<number, Role[]>();
    for (const r of this.roleList()) {
      for (const p of r.permissions) map.set(p.id, [...(map.get(p.id) ?? []), r]);
    }
    return map;
  });

  protected rolesWith(p: Permission): Role[] {
    return this.holders().get(p.id) ?? [];
  }

  protected names(roles: Role[]): string {
    return roles.map((r) => r.name).join(', ');
  }

  protected action(p: Permission): { icon: string; tone: string } {
    return ACTIONS[actionOf(p)] ?? OTHER_ACTION;
  }

  /** En "Por rol": ¿el rol elegido tiene este permiso? */
  protected granted(p: Permission): boolean {
    return this.selectedIds().has(p.id);
  }

  /** Cuántos permisos del módulo tiene el rol elegido. */
  protected grantedIn(g: PermissionGroup): number {
    return g.permissions.filter((p) => this.granted(p)).length;
  }

  /** Porcentaje de permisos del rol elegido (barra de avance). */
  protected readonly coverage = computed(() => {
    const r = this.selectedRole();
    return r && this.total() ? Math.round((r.permissions.length / this.total()) * 100) : 0;
  });

  protected setView(view: View): void {
    this.view.set(view);
    this.syncUrl();
  }

  protected selectRole(id: number): void {
    this.roleParam.set(id);
    this.syncUrl();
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
    const byRole = this.view() === 'role';
    void this.router.navigate([], {
      queryParams: {
        view: byRole ? 'role' : null,
        role: byRole ? (this.selectedRole()?.id ?? null) : null,
        search: this.search() || null,
        module: this.module() || null,
      },
      replaceUrl: true,
    });
  }
}
