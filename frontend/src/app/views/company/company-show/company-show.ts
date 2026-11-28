import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, linkedSignal, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { CurrentUserService } from '../../../core/auth/current-user.service';
import { liveQuery } from '../../../shared/data/live-query';
import { PageHeader } from '../../../shared/ui/page-header';
import { CompanyService } from '../company.service';

/**
 * Datos de la empresa (GET /company, permiso company.read).
 *
 * Es un registro único: no hay lista, alta ni eliminación, solo ver y editar.
 * Se refresca cada 5 s como las demás fichas: si otro administrador la
 * edita, aquí se ve sin recargar.
 */
@Component({
  selector: 'app-company-show',
  imports: [RouterLink, DatePipe, PageHeader],
  templateUrl: './company-show.html',
  styleUrl: './company-show.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CompanyShow {
  private readonly api = inject(CompanyService);
  private readonly currentUser = inject(CurrentUserService);

  protected readonly company = liveQuery(signal(0), () => this.api.get());
  protected readonly canEdit = computed(() => this.currentUser.has('company.update'));
  /** Si el logo no carga se muestran las iniciales. */
  protected readonly logoFailed = linkedSignal({ source: () => this.company.data()?.logoUrl, computation: () => false });
}
