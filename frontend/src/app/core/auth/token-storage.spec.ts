import { afterEach, describe, expect, it } from 'vitest';

import { TokenStorage } from './token-storage';

/** Simula cerrar el navegador: las cookies de sesión desaparecen, localStorage no. */
function closeBrowser(): void {
  document.cookie = 'session_alive=; path=/; max-age=0';
}

describe('TokenStorage: Recordarme', () => {
  const tokens = new TokenStorage();

  afterEach(() => {
    tokens.clear();
    closeBrowser();
    localStorage.clear();
  });

  it('sin Recordarme: la sesión sigue mientras el navegador esté abierto', () => {
    tokens.start('a', 'r', false);
    expect(tokens.closedWithBrowser()).toBe(false);
  });

  it('sin Recordarme: al cerrar el navegador la sesión debe terminar', () => {
    tokens.start('a', 'r', false);
    closeBrowser();
    expect(tokens.closedWithBrowser()).toBe(true);
  });

  it('con Recordarme: sobrevive al cierre del navegador', () => {
    tokens.start('a', 'r', true);
    closeBrowser();
    expect(tokens.closedWithBrowser()).toBe(false);
  });

  it('el refresh conserva el modo elegido en el login', () => {
    tokens.start('a', 'r', false);
    tokens.save('a2', 'r2');
    closeBrowser();
    expect(tokens.closedWithBrowser()).toBe(true);
  });

  it('una sesión anterior a la opción (sin modo guardado) no se cierra', () => {
    tokens.save('a', 'r');
    closeBrowser();
    expect(tokens.closedWithBrowser()).toBe(false);
  });

  it('cerrar sesión borra también el modo', () => {
    tokens.start('a', 'r', false);
    tokens.clear();
    expect(localStorage.getItem('session_persistent')).toBeNull();
    expect(tokens.closedWithBrowser()).toBe(false);
  });
});
