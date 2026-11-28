import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { CurrentUserService } from '../../../core/auth/current-user.service';
import { BrandService } from '../../../core/config/brand.service';
import { Avatar } from '../../../shared/ui/avatar';
import { PageHeader } from '../../../shared/ui/page-header';
import { ProfileProgress } from './profile-progress';

/**
 * Mi perfil (/profile): SOLO LECTURA (decisión del proyecto). Editar los
 * datos y la foto vive en profile-edit; la contraseña, en profile-password.
 *
 *   - Portada con saludo, foto, insignias, mis roles (el activo resaltado) y
 *     desde cuándo está en la empresa.
 *   - Información personal (con copiar), avance del perfil y Seguridad.
 *
 * Los datos salen de CurrentUserService (GET /users/me), la única fuente del
 * usuario actual: si otra pantalla los cambia, aquí se ven al instante.
 */
@Component({
  selector: 'app-profile-show',
  imports: [RouterLink, DatePipe, PageHeader, Avatar, ProfileProgress],
  templateUrl: './profile-show.html',
  styleUrl: './profile-show.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfileShow {
  private readonly currentUser = inject(CurrentUserService);
  protected readonly brand = inject(BrandService).brand;

  protected readonly user = this.currentUser.user;
  protected readonly activeRole = this.currentUser.activeRole;

  /** Saludo según la hora local. */
  protected readonly greeting = computed(() => {
    const h = new Date().getHours();
    return h < 12 ? 'Buenos días' : h < 19 ? 'Buenas tardes' : 'Buenas noches';
  });

  /** Celular de Perú en grupos de tres: 987 654 321. */
  protected formatPhone(phone: string): string {
    return phone.replace(/(\d{3})(?=\d)/g, '$1 ');
  }

  /** Copiar correo o celular: el ícono pasa a un check por 1,5 s. */
  protected readonly copied = signal<'email' | 'phone' | null>(null);
  protected copy(field: 'email' | 'phone', text: string): void {
    void navigator.clipboard?.writeText(text).then(() => {
      this.copied.set(field);
      setTimeout(() => this.copied.set(null), 1500);
    });
  }
}
