import { Injectable, effect, inject, signal } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { RouterStateSnapshot, TitleStrategy } from '@angular/router';

import { BrandService } from './brand.service';

/**
 * Título de la pestaña: "Usuarios | Mi Sistema". Cada ruta declara solo su
 * parte ("title: 'Usuarios'") y el nombre del sistema se agrega aquí.
 *
 * Es un effect sobre la página actual y la marca: si alguien cambia el nombre
 * del sistema en Configuración > Empresa, la pestaña se actualiza sin navegar.
 */
@Injectable({ providedIn: 'root' })
export class BrandTitleStrategy extends TitleStrategy {
  private readonly title = inject(Title);
  private readonly brand = inject(BrandService).brand;
  private readonly page = signal<string | undefined>(undefined);

  constructor() {
    super();
    effect(() => {
      const page = this.page();
      const name = this.brand().systemName;
      this.title.setTitle(page ? `${page} | ${name}` : name);
    });
  }

  override updateTitle(snapshot: RouterStateSnapshot): void {
    this.page.set(this.buildTitle(snapshot));
  }
}
