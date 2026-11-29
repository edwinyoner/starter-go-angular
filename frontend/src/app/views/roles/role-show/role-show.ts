import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { catchError, of } from 'rxjs';

import { AuditHistory } from '../../audit/audit-history';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQuery } from '../../../shared/data/live-query';
import { PageHeader } from '../../../shared/ui/page-header';
import { PermissionsService } from '../../permissions/permissions.service';
import { RolesService } from '../roles.service';
import { RoleModules } from './role-modules';


/**
 * Detalle de un rol (/roles/:id), SOLO LECTURA y en vivo, como la de usuarios:
 * las acciones (editar, eliminar) viven en la lista (decisión del proyecto).
 *
 *   - Portada: escudo, nombre, descripción, insignias, cifras y un anillo con
 *     la cobertura (cuántos permisos del sistema tiene).
 *   - Permisos por módulo con el diseño de Permisos > Por rol
 *     (app-role-modules): permitido, no permitido y fijo (candado de ADMIN).
 *   - Actividad (creación y última modificación). La cifra de usuarios va en la
 *     portada; la lista de usuarios no se muestra aquí (decisión del proyecto).
 *
 * El catálogo completo pide permissions.read; sin él, la tabla muestra solo
 * lo que el rol tiene.
 */
@Component({
  selector: 'app-role-show',
  imports: [RouterLink, DatePipe, PageHeader, RoleModules, AuditHistory],
  templateUrl: './role-show.html',
  styleUrl: './role-show.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoleShow {
  private readonly api = inject(RolesService);
  private readonly permissionsApi = inject(PermissionsService);
  private readonly currentUser = inject(CurrentUserService);

  readonly id = input.required<string>();

  /** En vivo: si otro admin cambia sus permisos, aquí se ve en 5 s. */
  protected readonly role = liveQuery(
    computed(() => Number(this.id())),
    (id) => this.api.get(id),
  );

  protected readonly catalog = toSignal(
    this.currentUser.has('permissions.read') ? this.permissionsApi.all().pipe(catchError(() => of(null))) : of(null),
    { initialValue: null },
  );

  /** Historial de cambios: solo con permiso de auditoría. */
  protected readonly canAudit = computed(() => this.currentUser.has('audit.read'));

  protected readonly isMyRole = computed(() => this.role.data()?.name === this.currentUser.activeRole());

  /** Total de permisos del sistema (o, sin catálogo, solo los del rol). */
  protected readonly total = computed(() => this.catalog()?.length ?? this.role.data()?.permissions.length ?? 0);
  protected readonly coverage = computed(() => {
    const total = this.total();
    return total ? Math.round(((this.role.data()?.permissions.length ?? 0) / total) * 100) : 0;
  });

}
