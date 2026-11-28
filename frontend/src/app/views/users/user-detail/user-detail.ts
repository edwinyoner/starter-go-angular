import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Observable, filter, switchMap } from 'rxjs';

import { toApiError } from '../../../core/api/api-error';
import { AuthService } from '../../../core/auth/auth.service';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQuery } from '../../../shared/data/live-query';
import { ConfirmService } from '../../../shared/ui/confirm-dialog';
import { PageHeader } from '../../../shared/ui/page-header';
import { PictureEditor } from '../../../shared/ui/picture-editor';
import { ToastService } from '../../../shared/ui/toast';
import { User, UsersApi } from '../users.api';
import { CredentialsDialog } from './credentials-dialog';

@Component({
  selector: 'app-user-detail',
  imports: [RouterLink, DatePipe, PageHeader, PictureEditor],
  templateUrl: './user-detail.html',
  styleUrl: './user-detail.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserDetail {
  private readonly api = inject(UsersApi);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  private readonly confirm = inject(ConfirmService);
  private readonly toast = inject(ToastService);
  private readonly auth = inject(AuthService);
  private readonly currentUser = inject(CurrentUserService);

  readonly id = input.required<string>();

  /** Se refresca solo cada 5 s: si otro admin lo edita, aquí se ve. */
  protected readonly user = liveQuery(
    computed(() => Number(this.id())),
    (id) => this.api.get(id),
  );
  protected readonly pictureBusy = signal(false);

  protected readonly isSelf = computed(() => Number(this.id()) === this.currentUser.user()?.id);
  // Lo que se puede hacer depende del permiso y de las reglas de protección:
  // nadie se elimina ni se reenvía credenciales a sí mismo.
  protected readonly canEdit = computed(() => this.currentUser.has('users.update'));
  protected readonly canDelete = computed(() => this.currentUser.has('users.delete') && !this.isSelf());
  protected readonly canSendCredentials = computed(() => this.canEdit() && !this.isSelf());
  protected readonly canEditPicture = computed(() => this.canEdit() || this.isSelf());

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

  protected uploadPicture(file: File): void {
    this.pictureRequest(this.api.setPicture(Number(this.id()), file), 'Foto actualizada.');
  }

  protected removePicture(): void {
    this.pictureRequest(this.api.removePicture(Number(this.id())), 'Foto eliminada.');
  }

  protected pictureInvalid(message: string): void {
    this.toast.error(message);
  }

  private pictureRequest(request: Observable<User>, message: string): void {
    this.pictureBusy.set(true);
    request.subscribe({
      next: () => {
        this.pictureBusy.set(false);
        this.toast.success(message);
        this.user.reload();
        // Si es la propia foto, el menú lateral debe mostrar la nueva ya.
        if (this.isSelf()) this.auth.loadMe().subscribe({ error: () => undefined });
      },
      error: (err: unknown) => {
        this.pictureBusy.set(false);
        const e = toApiError(err);
        this.toast.error(e.validationErrors?.['file'] ?? e.message);
      },
    });
  }
}
