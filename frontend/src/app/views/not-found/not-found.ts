import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';

@Component({
  selector: 'app-not-found',
  imports: [RouterLink],
  template: `
    <div class="card card-body not-found">
      <span class="code">404</span>
      <h1>Página no encontrada</h1>
      <p class="text-muted">La dirección no existe o fue movida.</p>
      <a class="btn btn-primary" routerLink="/dashboard">Volver al inicio</a>
    </div>
  `,
  styles: `
    .not-found {
      max-width: 480px;
      margin: var(--space-6) auto;
      text-align: center;
    }
    .code {
      display: block;
      font-size: 3.5rem;
      font-weight: 700;
      color: var(--primary-text);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NotFound {}
