import { ChangeDetectionStrategy, Component, computed, input, linkedSignal } from '@angular/core';

import { initialsOf } from '../../core/auth/current-user.service';

/**
 * Foto de perfil o, si no hay (o la imagen falla al cargar), las iniciales.
 * Así nunca se ve un ícono de imagen rota.
 */
@Component({
  selector: 'app-avatar',
  template: `
    @if (src() && !failed()) {
      <img [src]="src()" [alt]="name()" [class]="classes()" (error)="failed.set(true)" />
    } @else {
      <span [class]="classes()" role="img" [attr.aria-label]="name()">{{ initials() }}</span>
    }
  `,
  styles: ':host { display: inline-flex; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Avatar {
  readonly src = input<string | null>(null);
  readonly name = input('');
  readonly size = input<'sm' | 'md' | 'lg'>('md');

  /** Se reinicia sola cuando cambia la foto (p. ej. al subir una nueva). */
  protected readonly failed = linkedSignal({ source: this.src, computation: () => false });
  protected readonly initials = computed(() => initialsOf(this.name()));
  protected readonly classes = computed(() => (this.size() === 'md' ? 'avatar' : `avatar avatar-${this.size()}`));
}
