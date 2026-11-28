import { Directive, ElementRef, inject } from '@angular/core';
import { NgControl } from '@angular/forms';

/**
 * Campo que solo acepta dígitos: <input formControlName="phoneNumber" appDigitsOnly />.
 *
 * Limpia en el evento "input", que cubre lo tecleado, lo pegado y el
 * autocompletado del navegador. Una letra nunca llega al formulario: se
 * quita antes de que el validador la vea, así no aparece un error por
 * algo que el usuario ni siquiera ve escrito.
 */
@Directive({
  selector: 'input[appDigitsOnly]',
  host: { '(input)': 'clean()' },
})
export class DigitsOnly {
  private readonly control = inject(NgControl, { self: true });
  private readonly el = inject<ElementRef<HTMLInputElement>>(ElementRef);

  protected clean(): void {
    const input = this.el.nativeElement;
    const digits = input.value.replace(/\D/g, '');
    if (digits === input.value) return;
    // Conserva la posición del cursor descontando lo que se quitó antes de él.
    const caret = (input.selectionStart ?? digits.length) - (input.value.length - digits.length);
    input.value = digits;
    this.control.control?.setValue(digits);
    input.setSelectionRange(Math.max(caret, 0), Math.max(caret, 0));
  }
}
