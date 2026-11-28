import { Injectable } from '@angular/core';

const ACCESS_KEY = 'access_token';
const REFRESH_KEY = 'refresh_token';

/**
 * Guarda los tokens en localStorage, como el panel de referencia: así la
 * sesión se comparte entre pestañas y sobrevive a recargar la página.
 *
 * Por qué se lee SIEMPRE de localStorage y no se cachea en memoria: el
 * refresh token rota en cada uso. Si una pestaña lo renueva, las demás deben
 * usar el nuevo de inmediato; con una copia en memoria usarían el viejo.
 *
 * Riesgo conocido: un script inyectado (XSS) podría leer localStorage. La
 * defensa es no tener XSS (Angular escapa todo por defecto y el panel no usa
 * innerHTML con datos del usuario) y que el access token dure poco.
 */
@Injectable({ providedIn: 'root' })
export class TokenStorage {
  access(): string | null {
    return localStorage.getItem(ACCESS_KEY);
  }

  refresh(): string | null {
    return localStorage.getItem(REFRESH_KEY);
  }

  save(access: string, refresh: string): void {
    localStorage.setItem(ACCESS_KEY, access);
    localStorage.setItem(REFRESH_KEY, refresh);
  }

  clear(): void {
    localStorage.removeItem(ACCESS_KEY);
    localStorage.removeItem(REFRESH_KEY);
  }

  /** La clave que otra pestaña modifica cuando inicia o cierra sesión. */
  static readonly SESSION_KEY = REFRESH_KEY;
}
