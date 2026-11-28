import { Injectable } from '@angular/core';

const ACCESS_KEY = 'access_token';
const REFRESH_KEY = 'refresh_token';
/** '1' = "Recordarme" marcado; '0' = la sesión termina al cerrar el navegador. */
const PERSISTENT_KEY = 'session_persistent';
/** Cookie de sesión (sin vencimiento): el navegador la borra al cerrarse. */
const ALIVE_COOKIE = 'session_alive';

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

  /** Guarda los tokens (login y cada refresh). No cambia el modo de la sesión. */
  save(access: string, refresh: string): void {
    localStorage.setItem(ACCESS_KEY, access);
    localStorage.setItem(REFRESH_KEY, refresh);
    this.markAlive();
  }

  /**
   * Inicio de sesión: guarda los tokens y si la sesión debe sobrevivir al
   * cierre del navegador ("Recordarme").
   *
   * Por qué no sessionStorage para la sesión sin "Recordarme": sessionStorage
   * es por pestaña, y el panel comparte la sesión entre pestañas (el refresh
   * rota y todas deben ver el nuevo). Se sigue usando localStorage y una
   * cookie de sesión marca que el navegador sigue abierto: al cerrarlo, la
   * cookie desaparece y restoreSession sabe que debe terminar la sesión.
   */
  start(access: string, refresh: string, remember: boolean): void {
    localStorage.setItem(PERSISTENT_KEY, remember ? '1' : '0');
    this.save(access, refresh);
  }

  /**
   * true si la sesión era sin "Recordarme" y el navegador se cerró desde
   * entonces. Una sesión guardada antes de existir esta opción (sin la clave)
   * se respeta como persistente para no cerrar sesiones abiertas.
   */
  closedWithBrowser(): boolean {
    return this.refresh() !== null && localStorage.getItem(PERSISTENT_KEY) === '0' && !this.isAlive();
  }

  clear(): void {
    localStorage.removeItem(ACCESS_KEY);
    localStorage.removeItem(REFRESH_KEY);
    localStorage.removeItem(PERSISTENT_KEY);
  }

  private markAlive(): void {
    const secure = location.protocol === 'https:' ? '; Secure' : '';
    document.cookie = `${ALIVE_COOKIE}=1; path=/; SameSite=Strict${secure}`;
  }

  private isAlive(): boolean {
    return document.cookie.split(';').some((c) => c.trim() === `${ALIVE_COOKIE}=1`);
  }

  /** La clave que otra pestaña modifica cuando inicia o cierra sesión. */
  static readonly SESSION_KEY = REFRESH_KEY;
}
