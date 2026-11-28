import { Directive, TemplateRef, ViewContainerRef, effect, inject, input } from '@angular/core';

import { CurrentUserService } from './current-user.service';

/**
 * Muestra un bloque solo si el usuario tiene los permisos:
 *
 *   <button *appHasPermission="'users.create'">Crear</button>
 *   <div *appHasPermission="['users.update', 'users.delete']; any: true">...</div>
 *
 * Es un effect sobre los signals de CurrentUserService: si la sincronización
 * quita el permiso, el botón desaparece sin recargar.
 */
@Directive({ selector: '[appHasPermission]' })
export class HasPermission {
  private readonly currentUser = inject(CurrentUserService);
  private readonly template = inject(TemplateRef<unknown>);
  private readonly container = inject(ViewContainerRef);

  readonly appHasPermission = input.required<string | string[]>();
  /** true: basta con uno de los permisos. Por defecto se piden todos. */
  readonly appHasPermissionAny = input(false);

  private shown = false;

  constructor() {
    effect(() => {
      const required = ([] as string[]).concat(this.appHasPermission());
      const ok = this.appHasPermissionAny() ? this.currentUser.hasAny(...required) : this.currentUser.has(...required);
      if (ok && !this.shown) {
        this.container.createEmbeddedView(this.template);
      } else if (!ok && this.shown) {
        this.container.clear();
      }
      this.shown = ok;
    });
  }
}
