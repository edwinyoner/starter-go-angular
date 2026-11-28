import { ChangeDetectionStrategy, Component } from '@angular/core';

import { Avatar } from '../../shared/ui/avatar';
import { PageHeader } from '../../shared/ui/page-header';

/**
 * Guía de estilos (solo en desarrollo): muestra cada componente visual en el
 * tema actual. Sirve para revisar la marca de un cliente nuevo de un vistazo.
 */
@Component({
  selector: 'app-design-system',
  imports: [PageHeader, Avatar],
  templateUrl: './design-system.html',
  styles: `
    .swatch {
      height: 56px;
      border-radius: var(--radius);
      border: 1px solid var(--border);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DesignSystem {
  protected readonly swatches = [
    '--brand-900',
    '--brand-700',
    '--brand-500',
    '--brand-300',
    '--action-create',
    '--action-delete',
    '--action-edit',
    '--action-view',
    '--bg',
    '--surface',
    '--surface-2',
    '--border',
  ];
  protected readonly rows = [
    { name: 'Ana Pérez', email: 'ana@ejemplo.com', role: 'ADMIN', active: true },
    { name: 'Luis Torres', email: 'luis@ejemplo.com', role: 'OPERADOR', active: false },
  ];
}
