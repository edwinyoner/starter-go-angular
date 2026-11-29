import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';

import { liveQuery } from '../../shared/data/live-query';
import { AuditChanges } from './audit-changes';
import { AuditQuery } from './audit.models';
import { AuditService } from './audit.service';
import { actionInfo, actorLabel } from './audit-labels';

const LAST = 8;

/**
 * "Historial de cambios" de un registro (detalle de usuario o de rol): las
 * últimas acciones sobre él, en vivo, con el antes -> después. El componente
 * que lo usa decide si se muestra (permiso audit.read).
 */
@Component({
  selector: 'app-audit-history',
  imports: [DatePipe, RouterLink, AuditChanges],
  template: `
    <section class="card">
      <header class="card-header">
        <i class="fa-solid fa-clock-rotate-left head-icon" aria-hidden="true"></i>
        <h2>Historial de cambios</h2>
        @if (logs.data(); as p) {
          @if (p.totalElements > p.content.length) {
            <a class="btn btn-sm btn-view more" routerLink="/audit" [queryParams]="{ entity: entity(), entityId: entityId() }">
              Ver los {{ p.totalElements }}
            </a>
          }
        }
      </header>
      <div class="card-body">
        @if (logs.error(); as e) {
          <div class="alert alert-danger" role="alert">{{ e.message }}</div>
        }
        <ol class="history">
          @for (l of logs.data()?.content ?? []; track l.id) {
            @let a = info(l.action);
            <li>
              <span [class]="'dot tone-' + a.tone"><i [class]="a.icon" aria-hidden="true"></i></span>
              <div class="body">
                <div class="head">
                  <strong>{{ a.label }}</strong>
                  <small class="text-muted">
                    {{ actor(l) }}@if (l.activeRole) { · {{ l.activeRole }} } · {{ l.occurredAt | date: "dd/MM/yyyy 'a las' h:mm a" }}
                  </small>
                </div>
                <app-audit-changes [changes]="l.changes" />
              </div>
            </li>
          } @empty {
            @if (!logs.loading()) {
              <li class="text-muted">Aún no hay cambios registrados.</li>
            }
          }
        </ol>
      </div>
    </section>
  `,
  styleUrl: './audit-history.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AuditHistory {
  private readonly api = inject(AuditService);

  readonly entity = input.required<string>();
  readonly entityId = input.required<number>();

  private readonly query = computed<AuditQuery>(() => ({
    search: '',
    entity: this.entity(),
    entityId: this.entityId(),
    action: '',
    from: '',
    to: '',
    sortDirection: 'desc',
    page: 0,
    size: LAST,
  }));
  protected readonly logs = liveQuery(this.query, (q) => this.api.list(q));

  protected readonly info = actionInfo;
  protected readonly actor = actorLabel;
}
