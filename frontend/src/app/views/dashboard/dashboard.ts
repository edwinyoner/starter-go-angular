import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { CurrentUserService } from '../../core/auth/current-user.service';
import { PageHeader } from '../../shared/ui/page-header';

/** Inicio del panel. En la fase 5c se llenará con datos reales. */
@Component({
  selector: 'app-dashboard',
  imports: [PageHeader],
  template: `
    <app-page-header heading="Dashboard" icon="fa-solid fa-gauge-high" [subtitle]="'Bienvenido, ' + fullName()" />
    <div class="card card-body">
      <p class="text-muted">Aquí irán los indicadores del sistema.</p>
    </div>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Dashboard {
  protected readonly fullName = inject(CurrentUserService).fullName;
}
