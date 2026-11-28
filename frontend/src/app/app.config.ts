import { ViewportScroller, registerLocaleData } from '@angular/common';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import localeEsPe from '@angular/common/locales/es-PE';
import { ApplicationConfig, LOCALE_ID, inject, provideAppInitializer, provideBrowserGlobalErrorListeners } from '@angular/core';
import { TitleStrategy, provideRouter, withComponentInputBinding, withInMemoryScrolling } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { routes } from './app.routes';
import { authInterceptor } from './core/auth/auth.interceptor';
import { AuthService } from './core/auth/auth.service';
import { BrandService } from './core/config/brand.service';
import { BrandTitleStrategy } from './core/config/title-strategy';
import { ThemeService } from './core/theme/theme.service';

// Fechas y números en español de Perú (p. ej. "27 nov. 2026, 22:40").
registerLocaleData(localeEsPe);

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // withComponentInputBinding: ?token= llega como input() del componente.
    // withInMemoryScrolling: /profile#permissions baja a esa sección (menú de
    // usuario) y cada vista nueva empieza arriba.
    provideRouter(
      routes,
      withComponentInputBinding(),
      withInMemoryScrolling({ anchorScrolling: 'enabled', scrollPositionRestoration: 'enabled' }),
    ),
    provideHttpClient(withInterceptors([authInterceptor])),
    { provide: TitleStrategy, useClass: BrandTitleStrategy },
    { provide: LOCALE_ID, useValue: 'es-PE' },
    // Antes de la primera navegación: aplicar el tema, cargar la marca de la
    // empresa (el login ya sale con su nombre) y, si hay tokens guardados,
    // recuperar al usuario. Así los guards ya saben si hay sesión y recargar
    // la página no manda al login. Marca y sesión van en paralelo.
    // Al bajar a un #ancla, dejar libre el alto de la barra superior fija
    // (Angular calcula el desplazamiento y no usa scroll-margin del CSS).
    provideAppInitializer(() => {
      const root = getComputedStyle(document.documentElement);
      const header = parseFloat(root.getPropertyValue('--header-height')) || 60;
      inject(ViewportScroller).setOffset([0, header + 16]);
    }),
    provideAppInitializer(() => {
      inject(ThemeService);
      return Promise.all([firstValueFrom(inject(BrandService).load()), firstValueFrom(inject(AuthService).restore())]).then(
        () => undefined,
      );
    }),
  ],
};
