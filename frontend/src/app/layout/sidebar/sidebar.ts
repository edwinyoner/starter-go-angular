import { ChangeDetectionStrategy, Component, computed, inject, input, linkedSignal, output } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';

import { environment } from '../../../environments/environment';
import { BrandService } from '../../core/config/brand.service';
import { CurrentUserService } from '../../core/auth/current-user.service';
import { Avatar } from '../../shared/ui/avatar';
import { DEV_NAV, NAV, NavSection } from '../nav';

@Component({
  selector: 'app-sidebar',
  imports: [RouterLink, RouterLinkActive, Avatar],
  templateUrl: './sidebar.html',
  styleUrl: './sidebar.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Sidebar {
  private readonly currentUser = inject(CurrentUserService);

  readonly collapsed = input(false);
  /** Se emite al elegir una opción (en celular cierra el menú). */
  readonly navigate = output<void>();
  readonly toggle = output<void>();

  protected readonly brand = inject(BrandService).brand;
  /** Si el logo no carga se vuelve a las iniciales; se reinicia al cambiar de logo. */
  protected readonly logoFailed = linkedSignal({ source: () => this.brand().logoUrl, computation: () => false });
  protected readonly user = this.currentUser.user;
  protected readonly fullName = this.currentUser.fullName;
  protected readonly activeRole = this.currentUser.activeRole;

  /**
   * Secciones visibles: cada opción se muestra solo si el usuario tiene sus
   * permisos, y una sección sin opciones desaparece completa. Es un computed:
   * al cambiar los permisos en vivo, el menú se recalcula solo.
   *
   * Ocultar una opción es comodidad, no seguridad: la API rechaza igual
   * cualquier petición sin permiso.
   */
  protected readonly sections = computed<NavSection[]>(() => {
    this.currentUser.user(); // dependencia: recalcular cuando cambie el usuario
    const all = environment.production ? NAV : [...NAV, DEV_NAV];
    return all
      .map((s) => ({ ...s, items: s.items.filter((i) => !i.permissions || this.currentUser.has(...i.permissions)) }))
      .filter((s) => s.items.length > 0);
  });
}
