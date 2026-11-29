import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * Encabezado de cada vista: título, descripción y, a la derecha, los botones
 * que la vista ponga dentro (<app-page-header>...botones...</app-page-header>).
 */
@Component({
  selector: 'app-page-header',
  template: `
    <div class="page-header">
      <div>
        <h1>
          @if (icon()) {
            <i [class]="icon()" aria-hidden="true"></i>
          }
          {{ heading() }}
        </h1>
        @if (subtitle()) {
          <p class="text-muted">{{ subtitle() }}</p>
        }
      </div>
      <div class="row"><ng-content /></div>
    </div>
  `,
  styles: `
    .page-header {
      display: flex;
      align-items: flex-end;
      justify-content: space-between;
      gap: var(--space-4);
      flex-wrap: wrap;
      margin-bottom: var(--space-5);
    }
    h1 {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin: 0;
    }
    h1 i {
      color: var(--primary-text);
      font-size: 0.85em;
    }
    p {
      margin: var(--space-1) 0 0;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PageHeader {
  /**
   * Título visible. Se llama heading y no title a propósito: un atributo
   * title en el elemento haría que el navegador muestre ese texto como
   * tooltip al pasar el mouse por todo el componente.
   */
  readonly heading = input.required<string>();
  readonly subtitle = input('');
  readonly icon = input('');
}
