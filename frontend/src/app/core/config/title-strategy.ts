import { Injectable, inject } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { RouterStateSnapshot, TitleStrategy } from '@angular/router';

import { BRAND } from './brand';

/**
 * Título de la pestaña: "Usuarios | Starter". Cada ruta declara solo su
 * parte ("title: 'Usuarios'") y la marca se agrega aquí, en un solo lugar.
 */
@Injectable({ providedIn: 'root' })
export class BrandTitleStrategy extends TitleStrategy {
  private readonly title = inject(Title);

  override updateTitle(snapshot: RouterStateSnapshot): void {
    const page = this.buildTitle(snapshot);
    this.title.setTitle(page ? `${page} | ${BRAND.name}` : BRAND.name);
  }
}
