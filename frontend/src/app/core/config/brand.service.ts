import { HttpClient } from '@angular/common/http';
import { DOCUMENT, Injectable, computed, effect, inject, signal } from '@angular/core';
import { Observable, catchError, map, of } from 'rxjs';

import { environment } from '../../../environments/environment';
import { BRAND } from './brand';

/** El de index.html: se usa mientras la empresa no tenga logo. */
const DEFAULT_FAVICON = 'favicon.ico';

/** Lo que el panel necesita de la empresa para mostrar su marca. */
export interface Brand {
  /** Nombre comercial de la empresa: pie con los derechos y "En <empresa> desde". */
  name: string;
  /** Nombre del sistema: login sin logo, menú lateral, pestaña y correos. */
  systemName: string;
  tagline: string;
  initials: string;
  /** Logo original: menú lateral, favicon y el resto del panel. */
  logoUrl: string | null;
  /** Copia sin margen vacío: solo la cabecera de las tarjetas de acceso. */
  logoTrimmedUrl: string | null;
}

interface PublicCompany {
  tradeName: string;
  systemName: string;
  tagline: string;
  initials: string;
  logoUrl: string | null;
  logoTrimmedUrl?: string | null;
}

/**
 * Marca de la empresa (tabla company) para el login, el menú lateral y el
 * título de la pestaña.
 *
 *   - Se carga una vez al arrancar (provideAppInitializer), antes de la
 *     primera pantalla: así el login ya sale con el nombre correcto, sin
 *     parpadear desde el de respaldo.
 *   - Usa la ruta PÚBLICA /company/public porque el login no tiene sesión; los
 *     datos sensibles (RUC, contacto) quedan detrás de company.read.
 *   - Si la API falla, se queda la marca de respaldo (brand.ts) y el panel
 *     sigue funcionando: la marca nunca debe impedir iniciar sesión.
 *   - Después de editar la empresa se llama a load() otra vez y todo lo que
 *     lee la signal se actualiza solo.
 */
@Injectable({ providedIn: 'root' })
export class BrandService {
  private readonly http = inject(HttpClient);

  private readonly state = signal<Brand>({
    name: BRAND.name,
    systemName: BRAND.systemName,
    tagline: BRAND.tagline,
    initials: BRAND.initials,
    logoUrl: null,
    logoTrimmedUrl: null,
  });

  readonly brand = this.state.asReadonly();
  /** Quien desarrolló el sistema (Winner Systems): no cambia por cliente. */
  readonly owner = BRAND.owner;
  /**
   * "Desarrollado por ..." solo cuando la empresa es otra (un cliente). Si el
   * sistema es de la misma empresa que lo desarrolló, sería repetir el nombre.
   */
  readonly credit = computed(() => (same(this.state().name, this.owner) ? null : this.owner));

  constructor() {
    // Favicon = logo de la empresa (opción A). Sin logo, o
    // si se quita, vuelve el favicon.ico por defecto de index.html. Al ser un
    // effect, cambia en la pestaña apenas se guarda un logo nuevo.
    const document = inject(DOCUMENT);
    effect(() => setFavicon(document, this.state().logoUrl ?? DEFAULT_FAVICON));
  }

  /** Nunca falla: ante un error conserva la marca actual. */
  load(): Observable<void> {
    return this.http.get<PublicCompany>(`${environment.apiUrl}/company/public`).pipe(
      map((c) => {
        this.state.set({
          name: c.tradeName,
          systemName: c.systemName,
          tagline: c.tagline,
          initials: c.initials,
          logoUrl: c.logoUrl,
          logoTrimmedUrl: c.logoTrimmedUrl ?? null,
        });
      }),
      catchError(() => of(undefined)),
    );
  }
}

/** Compara nombres sin importar mayúsculas, tildes ni espacios extra. */
function same(a: string, b: string): boolean {
  const norm = (v: string) =>
    v
      .normalize('NFD')
      .replace(/\p{M}/gu, '')
      .replace(/\s+/g, ' ')
      .trim()
      .toLowerCase();
  return norm(a) === norm(b);
}

/**
 * Cambia el <link rel="icon"> de la página. Se quita "type" porque el logo es
 * PNG o JPG, no .ico: con un tipo equivocado algunos navegadores lo ignoran.
 */
function setFavicon(document: Document, href: string): void {
  let link = document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
  if (!link) {
    link = document.createElement('link');
    link.rel = 'icon';
    document.head.appendChild(link);
  }
  link.removeAttribute('type');
  if (link.getAttribute('href') !== href) link.href = href;
}

