import { registerLocaleData } from '@angular/common';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import localeEsPe from '@angular/common/locales/es-PE';
import { ApplicationConfig, LOCALE_ID, inject, provideAppInitializer, provideBrowserGlobalErrorListeners } from '@angular/core';
import { TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { routes } from './app.routes';
import { authInterceptor } from './core/auth/auth.interceptor';
import { AuthService } from './core/auth/auth.service';
import { BrandTitleStrategy } from './core/config/title-strategy';
import { ThemeService } from './core/theme/theme.service';

// Fechas y números en español de Perú (p. ej. "27 nov. 2026, 22:40").
registerLocaleData(localeEsPe);

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // withComponentInputBinding: ?token= llega como input() del componente.
    provideRouter(routes, withComponentInputBinding()),
    provideHttpClient(withInterceptors([authInterceptor])),
    { provide: TitleStrategy, useClass: BrandTitleStrategy },
    { provide: LOCALE_ID, useValue: 'es-PE' },
    // Antes de la primera navegación: aplicar el tema y, si hay tokens
    // guardados, recuperar al usuario. Así los guards ya saben si hay sesión
    // y recargar la página no manda al login.
    provideAppInitializer(() => {
      inject(ThemeService);
      return firstValueFrom(inject(AuthService).restore());
    }),
  ],
};
