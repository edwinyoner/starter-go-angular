import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { PermissionGroup, actionLabel, actionOf, groupByModule } from '../../permissions/permission-groups';
import { Permission } from '../../permissions/permissions.models';
import { Role } from '../roles.models';

/** Ícono y color de cada acción: los mismos que en la vista de permisos. */
const ACTIONS: Record<string, { icon: string; tone: string }> = {
  read: { icon: 'fa-solid fa-eye', tone: 'view' },
  create: { icon: 'fa-solid fa-plus', tone: 'create' },
  update: { icon: 'fa-solid fa-pen', tone: 'edit' },
  delete: { icon: 'fa-solid fa-trash', tone: 'delete' },
  restore: { icon: 'fa-solid fa-trash-arrow-up', tone: 'create' },
};
const OTHER_ACTION = { icon: 'fa-solid fa-key', tone: 'other' };

/**
 * Permisos de un rol por módulo, con el mismo diseño que Permisos > Por rol:
 * una tarjeta por módulo, cada permiso con el ícono y color de su acción y
 * su estado (Permitido / No permitido / Fijo).
 *
 * Con el catálogo (permissions.read) se ve también lo que NO tiene; sin él,
 * solo lo que tiene.
 */
@Component({
  selector: 'app-role-modules',
  templateUrl: './role-modules.html',
  styleUrl: './role-modules.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoleModules {
  readonly role = input.required<Role>();
  readonly catalog = input<Permission[] | null>(null);

  protected readonly label = actionLabel;

  private readonly granted = computed(() => new Set(this.role().permissions.map((p) => p.id)));
  private readonly locked = computed(() => new Set(this.role().lockedPermissions ?? []));

  protected readonly groups = computed<PermissionGroup[]>(() => groupByModule(this.catalog() ?? this.role().permissions));

  protected action(p: Permission): { icon: string; tone: string } {
    return ACTIONS[actionOf(p)] ?? OTHER_ACTION;
  }

  protected isGranted(p: Permission): boolean {
    return this.granted().has(p.id);
  }

  protected isLocked(p: Permission): boolean {
    return this.locked().has(p.name);
  }

  protected grantedIn(g: PermissionGroup): number {
    return g.permissions.filter((p) => this.isGranted(p)).length;
  }
}
