import { ChangeDetectionStrategy, Component, input, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';

/**
 * Campo de contraseña con botón para mostrarla u ocultarla. Recibe el
 * FormControl del formulario, así las validaciones siguen en el formulario.
 */
@Component({
  selector: 'app-password-input',
  imports: [ReactiveFormsModule],
  template: `
    <div class="input-group">
      <input
        class="input"
        [id]="inputId()"
        [type]="visible() ? 'text' : 'password'"
        [formControl]="control()"
        [attr.autocomplete]="autocomplete()"
        [class.is-invalid]="invalid()"
        [attr.aria-invalid]="invalid()"
        [attr.aria-describedby]="describedBy() || null"
      />
      <button
        type="button"
        class="btn btn-ghost btn-icon input-addon"
        (click)="visible.set(!visible())"
        [attr.aria-label]="visible() ? 'Ocultar contraseña' : 'Mostrar contraseña'"
        [attr.aria-pressed]="visible()"
      >
        <i class="fa-solid" [class.fa-eye]="!visible()" [class.fa-eye-slash]="visible()" aria-hidden="true"></i>
      </button>
    </div>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PasswordInput {
  readonly control = input.required<FormControl<string>>();
  readonly inputId = input.required<string>();
  readonly autocomplete = input<'current-password' | 'new-password'>('current-password');
  readonly invalid = input(false);
  readonly describedBy = input('');
  protected readonly visible = signal(false);
}
