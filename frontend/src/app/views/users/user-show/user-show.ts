import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { AuditHistory } from '../../audit/audit-history';
import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQuery } from '../../../shared/data/live-query';
import { PageHeader } from '../../../shared/ui/page-header';
import { Avatar } from '../../../shared/ui/avatar';
import { UsersService } from '../users.service';
import { UserAccess } from './user-access';

/**
 * Detalle de un usuario (/users/:id), SOLO LECTURA y en vivo. Las acciones
 * (editar, eliminar, reenviar credenciales) viven en la lista y en Editar,
 * para no repetir botones en dos lugares (decisión del proyecto).
 *
 *   - Portada: foto con indicador de estado, nombre, insignias y cifras.
 *   - Información personal (correo y celular con botón de copiar).
 *   - Acceso al panel: si puede iniciar sesión y, si no, qué le falta
 *     (app-user-access).
 *   - Roles (solo informativos) y actividad con fechas exactas.
 */
@Component({
  selector: 'app-user-show',
  imports: [RouterLink, DatePipe, PageHeader, Avatar, UserAccess, AuditHistory],
  templateUrl: './user-show.html',
  styleUrl: './user-show.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserShow {
  private readonly api = inject(UsersService);
  private readonly currentUser = inject(CurrentUserService);

  readonly id = input.required<string>();

  /** Se refresca solo cada 5 s: si otro admin lo edita, aquí se ve. */
  protected readonly user = liveQuery(
    computed(() => Number(this.id())),
    (id) => this.api.get(id),
  );

  /** Historial de cambios: solo con permiso de auditoría. */
  protected readonly canAudit = computed(() => this.currentUser.has('audit.read'));

  protected readonly isSelf = computed(() => Number(this.id()) === this.currentUser.user()?.id);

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
}
