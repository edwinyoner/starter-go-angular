import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import { PAGE_SIZES } from '../data/page';

/**
 * Paginación nativa (sin librerías). La API numera desde 0; al usuario se le
 * muestra desde 1.
 */
@Component({
  selector: 'app-pagination',
  template: `
    <nav class="pagination" aria-label="Paginación">
      <span class="text-muted">
        @if (total() === 0) {
          Sin resultados
        } @else {
          {{ from() }}-{{ to() }} de {{ total() }}
        }
      </span>
      <span class="spacer"></span>
      <label class="row text-muted">
        Por página
        <select class="select size" [value]="size()" (change)="sizeChange.emit(+$any($event.target).value)">
          @for (s of sizes; track s) {
            <option [value]="s" [selected]="s === size()">{{ s }}</option>
          }
        </select>
      </label>
      <!-- Anterior, página y siguiente van juntos: en un celular angosto bajan
           de línea en bloque, sin dejar una flecha sola. -->
      <span class="pager">
        <button type="button" class="btn btn-sm btn-icon" [disabled]="page() === 0" (click)="pageChange.emit(page() - 1)" aria-label="Página anterior">
          <i class="fa-solid fa-chevron-left" aria-hidden="true"></i>
        </button>
        <span aria-current="page">{{ page() + 1 }} / {{ pages() || 1 }}</span>
        <button
          type="button"
          class="btn btn-sm btn-icon"
          [disabled]="page() + 1 >= pages()"
          (click)="pageChange.emit(page() + 1)"
          aria-label="Página siguiente"
        >
          <i class="fa-solid fa-chevron-right" aria-hidden="true"></i>
        </button>
      </span>
    </nav>
  `,
  styles: `
    .pagination {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      flex-wrap: wrap;
      padding: var(--space-3) var(--space-4);
      border-top: 1px solid var(--border);
    }
    .pager {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      white-space: nowrap;
    }
    .size {
      width: auto;
      min-height: 30px;
      /* El derecho deja sitio a la flecha que dibuja .select. */
      padding: 0 calc(var(--space-2) + 1.5rem) 0 var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Pagination {
  readonly page = input.required<number>();
  readonly size = input.required<number>();
  readonly total = input.required<number>();
  readonly pages = input.required<number>();
  readonly pageChange = output<number>();
  readonly sizeChange = output<number>();

  protected readonly sizes = PAGE_SIZES;
  protected readonly from = computed(() => this.page() * this.size() + 1);
  protected readonly to = computed(() => Math.min((this.page() + 1) * this.size(), this.total()));
}
