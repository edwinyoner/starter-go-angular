import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { filter, switchMap } from 'rxjs';

import { toApiError } from '../../../core/http/api-error';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQuery } from '../../../shared/data/live-query';
import { ConfirmService } from '../../../shared/ui/confirm-dialog';
import { PageHeader } from '../../../shared/ui/page-header';
import { Avatar } from '../../../shared/ui/avatar';
import { ToastService } from '../../../shared/ui/toast';
import { SELF_DELETE } from '../users-rules';
import { UsersService } from '../users.service';
import { User } from '../users.models';
import { CredentialsDialog } from './credentials-dialog';
import { UserAccess } from './user-access';

/**
 * Ficha de un usuario (/users/:id), en vivo:
 *
 *   - Portada: foto con indicador de estado, nombre, insignias y cifras.
 *   - Información personal (correo y celular con botón de copiar).
 *   - Acceso al panel: si puede iniciar sesión y, si no, qué le falta y el
 *     botón para resolverlo (app-user-access).
 *   - Roles (solo informativos) y actividad con fechas exactas.
 */
@Component({
  selector: 'app-user-show',
  imports: [RouterLink, DatePipe, PageHeader, Avatar, UserAccess],
  templateUrl: './user-show.html',
  styleUrl: './user-show.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserShow {
  private readonly api = inject(UsersService);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  private readonly confirm = inject(ConfirmService);
  private readonly toast = inject(ToastService);
  private readonly currentUser = inject(CurrentUserService);

  readonly id = input.required<string>();

  /** Se refresca solo cada 5 s: si otro admin lo edita, aquí se ve. */
  protected readonly user = liveQuery(
    computed(() => Number(this.id())),
    (id) => this.api.get(id),
  );

  protected readonly isSelf = computed(() => Number(this.id()) === this.currentUser.user()?.id);
  // Lo que se puede hacer depende del permiso y de las reglas de protección:
  // nadie se elimina ni se reenvía credenciales a sí mismo.
  protected readonly canEdit = computed(() => this.currentUser.has('users.update'));
  /** Con permiso se muestra siempre; si es uno mismo, deshabilitado (la API también lo rechaza). */
  protected readonly canDelete = computed(() => this.currentUser.has('users.delete'));
  protected readonly SELF_DELETE = SELF_DELETE;
  protected readonly canSendCredentials = computed(() => this.canEdit() && !this.isSelf());
  /** Celular de Perú en grupos de tres: 987 654 321. */
  protected formatPhone(phone: string): string {
    return phone.replace(/(\d{3})(?=\d)/g, '$1 ');
  }

  /** Copiar correo o celular: el ícono de ese campo pasa a un check por 1,5 s. */
  protected readonly copied = signal<'email' | 'phone' | null>(null);
  protected copy(field: 'email' | 'phone', text: string): void {
    void navigator.clipboard?.writeText(text).then(() => {
      this.copied.set(field);
      setTimeout(() => this.copied.set(null), 1500);
    });
  }

  protected sendCredentials(u: User): void {
    this.dialog
      .open<boolean>(CredentialsDialog, { data: u, backdropClass: ['cdk-overlay-dark-backdrop', 'app-backdrop'] })
      .closed.pipe(filter(Boolean))
      .subscribe(() => {
        this.toast.success(`Credenciales enviadas a ${u.email}.`);
        this.user.reload();
      });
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
        switchMap(() => this.api.delete(u.id)),
      )
      .subscribe({
        next: () => {
          this.toast.success(`${u.fullName} fue enviado a la papelera.`);
          void this.router.navigate(['/users']);
        },
        error: (err: unknown) => this.toast.error(toApiError(err).message),
      });
  }
}
