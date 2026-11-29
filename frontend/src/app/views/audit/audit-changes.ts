import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { AuditLog } from './audit.models';
import { changeRows } from './audit-labels';

/**
 * El antes -> después de un registro de auditoría. Lo usan la vista
 * Auditoría y el historial del detalle de usuario y de rol.
 */
@Component({
  selector: 'app-audit-changes',
  template: `
    @if (rows().length) {
      <dl class="changes">
        @for (r of rows(); track r.field) {
          <div class="change">
            <dt>{{ r.label }}</dt>
            <dd>
              @if (r.before !== null) {
                <span class="before">{{ r.before }}</span>
                <i class="fa-solid fa-arrow-right arrow" aria-label="cambió a"></i>
              }
              <span class="after">{{ r.after }}</span>
            </dd>
          </div>
        }
      </dl>
    }
  `,
  styles: `
    .changes {
      display: grid;
      gap: var(--space-1);
      margin: 0;
      font-size: var(--text-sm);
    }
    .change {
      display: grid;
      grid-template-columns: 9rem 1fr;
      gap: var(--space-3);
    }
    dt {
      color: var(--text-muted);
    }
    dd {
      margin: 0;
      overflow-wrap: anywhere;
    }
    .before {
      color: var(--text-muted);
      text-decoration: line-through;
    }
    .arrow {
      margin: 0 var(--space-2);
      font-size: var(--text-xs);
      color: var(--text-muted);
    }
    .after {
      font-weight: 600;
    }
    @media (max-width: 560px) {
      .change {
        grid-template-columns: 1fr;
        gap: 0;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AuditChanges {
  readonly changes = input<AuditLog['changes']>(null);
  protected readonly rows = computed(() => changeRows(this.changes()));
}
