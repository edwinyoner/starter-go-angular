import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { filter, switchMap } from 'rxjs';

import { toApiError } from '../../../core/http/api-error';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQuery } from '../../../shared/data/live-query';
import { ConfirmService } from '../../../shared/ui/confirm-dialog';
import { PageHeader } from '../../../shared/ui/page-header';
import { ToastService } from '../../../shared/ui/toast';
import { actionLabel, groupByModule } from '../../permissions/permission-groups';
import { RolesService } from '../roles.service';
import { Role } from '../roles.models';
import { canDeleteRole, canEditRole, deleteBlockedReason, usersLabel } from '../role-rules';

@Component({
  selector: 'app-role-show',
  imports: [RouterLink, DatePipe, PageHeader],
  templateUrl: './role-show.html',
  styleUrl: './role-show.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoleShow {
  private readonly api = inject(RolesService);
  private readonly router = inject(Router);
  private readonly confirm = inject(ConfirmService);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);

  readonly id = input.required<string>();

  /** En vivo: si otro admin cambia sus permisos, aquí se ve en 5 s. */
  protected readonly role = liveQuery(
    computed(() => Number(this.id())),
    (id) => this.api.get(id),
  );
  protected readonly groups = computed(() => groupByModule(this.role.data()?.permissions ?? []));
  protected readonly label = actionLabel;
  protected readonly usersLabel = usersLabel;
  protected readonly blockedReason = deleteBlockedReason;

  // El formulario de edición necesita el catálogo de permisos (permissions.read).
  protected readonly canEdit = computed(() => {
    const r = this.role.data();
    return !!r && canEditRole(r) && this.currentUser.has('roles.update', 'permissions.read');
  });
  protected readonly canDeleteAtAll = computed(() => this.currentUser.has('roles.delete') && !this.role.data()?.systemRole);
  protected readonly deletable = computed(() => {
    const r = this.role.data();
    return !!r && canDeleteRole(r);
  });
  protected readonly canSeeUsers = computed(() => this.currentUser.has('users.read'));
  protected readonly isMyRole = computed(() => this.role.data()?.name === this.currentUser.activeRole());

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
        switchMap(() => this.api.delete(r.id)),
      )
      .subscribe({
        next: () => {
          this.toast.success(`El rol ${r.name} fue enviado a la papelera.`);
          void this.router.navigate(['/roles']);
        },
        error: (err: unknown) => {
          this.toast.error(toApiError(err).message);
          this.role.reload();
        },
      });
  }
}
