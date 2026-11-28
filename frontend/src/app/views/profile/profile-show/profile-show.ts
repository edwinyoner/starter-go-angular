import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { RouterLink } from '@angular/router';

import { CurrentUserService } from '../../../core/auth/current-user.service';
import { Avatar } from '../../../shared/ui/avatar';
import { PageHeader } from '../../../shared/ui/page-header';
import { actionLabel, groupByModule } from '../../permissions/permission-groups';

/**
 * Mi perfil (GET /profile): SOLO LECTURA (decisión del proyecto). Editar los datos
 * y la foto vive en profile-edit; la contraseña, en profile-password.
 *
 * Los datos salen de CurrentUserService (GET /users/me), la única fuente del
 * usuario actual: si otra pantalla los cambia, aquí se ven al instante.
 */
@Component({
  selector: 'app-profile-show',
  imports: [RouterLink, PageHeader, Avatar],
  templateUrl: './profile-show.html',
  styleUrl: './profile-show.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfileShow {
  private readonly currentUser = inject(CurrentUserService);

  protected readonly user = this.currentUser.user;
  protected readonly activeRole = this.currentUser.activeRole;
  protected readonly label = actionLabel;

  /** Permisos del rol activo agrupados por módulo (solo nombres: no hace falta el catálogo). */
  protected readonly permissionGroups = computed(() =>
    groupByModule(
      (this.user()?.activePermissions ?? []).map((name, i) => ({
        id: i,
        name,
        description: null,
        module: name.split('.')[0],
      })),
    ),
  );
}
