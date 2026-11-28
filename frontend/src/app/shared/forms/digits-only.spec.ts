import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, ReactiveFormsModule } from '@angular/forms';

import { DigitsOnly } from './digits-only';

@Component({
  imports: [ReactiveFormsModule, DigitsOnly],
  template: `<input [formControl]="phone" appDigitsOnly />`,
})
class Host {
  readonly phone = new FormControl('', { nonNullable: true });
}

describe('DigitsOnly', () => {
  function type(text: string) {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const input: HTMLInputElement = fixture.nativeElement.querySelector('input');
    input.value = text;
    input.dispatchEvent(new Event('input'));
    return { input, control: fixture.componentInstance.phone };
  }

  it('quita letras, espacios y símbolos (también al pegar)', () => {
    const { input, control } = type('98a7 65-43b21');
    expect(input.value).toBe('987654321');
    expect(control.value).toBe('987654321');
  });

  it('deja intactos los dígitos', () => {
    const { control } = type('987654321');
    expect(control.value).toBe('987654321');
  });
});
