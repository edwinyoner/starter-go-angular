import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, catchError, firstValueFrom, of, shareReplay } from 'rxjs';

import { environment } from '../../../environments/environment';

/** Lo que publica GET /auth/captcha: el proveedor y su clave pública. */
export interface CaptchaConfig {
  provider: 'none' | 'turnstile' | 'recaptcha';
  siteKey?: string;
}

/** Lo mínimo que usamos de los scripts de cada proveedor. */
interface TurnstileApi {
  render(el: HTMLElement, opts: Record<string, unknown>): string;
  reset(id: string): void;
  remove(id: string): void;
}
interface RecaptchaApi {
  enterprise: { ready(cb: () => void): void; execute(siteKey: string, opts: { action: string }): Promise<string> };
}
type CaptchaWindow = Window & { turnstile?: TurnstileApi; grecaptcha?: RecaptchaApi };

const SCRIPTS = {
  turnstile: 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit',
  recaptcha: 'https://www.google.com/recaptcha/enterprise.js?render=',
};

/** Acción con la que la API valida el token (debe coincidir con app.go). */
const ACTION = 'login';

/** Si el proveedor pide un desafío visible, se le da tiempo a la persona. */
const TOKEN_TIMEOUT_MS = 60_000;

/**
 * Captcha del login, con el proveedor que elija la API (CAPTCHA_PROVIDER).
 *
 *   - none: no hace nada (desarrollo).
 *   - turnstile: el widget se VE en el login (decisión del proyecto: da
 *     confianza a los clientes). Se resuelve al abrir la página ("Correcto")
 *     y, en modo Gestionado, pide un clic solo al tráfico de riesgo.
 *   - recaptcha (v3 de Google Cloud): siempre invisible; da un puntaje.
 *
 * El script del proveedor se carga recién al abrir el login, no en todo el
 * panel. Cada token sirve para UN intento: se pide uno nuevo en cada envío.
 */
@Injectable({ providedIn: 'root' })
export class CaptchaService {
  private readonly http = inject(HttpClient);
  private readonly win = window as CaptchaWindow;

  /** Si la consulta falla, se sigue sin captcha: la API decidirá. */
  readonly config$: Observable<CaptchaConfig> = this.http
    .get<CaptchaConfig>(`${environment.apiUrl}/auth/captcha`)
    .pipe(
      catchError(() => of<CaptchaConfig>({ provider: 'none' })),
      shareReplay({ bufferSize: 1, refCount: false }),
    );

  private scripts = new Map<string, Promise<void>>();
  private widgetId: string | null = null;
  /** Token listo para el próximo intento (Turnstile lo emite al resolverse). */
  private current: string | null = null;
  private pending: { resolve: (t: string) => void; reject: (e: unknown) => void } | null = null;

  /** Prepara el captcha en el contenedor del login (Turnstile lo necesita). */
  async attach(container: HTMLElement): Promise<void> {
    const cfg = await firstValueFrom(this.config$);
    if (cfg.provider === 'recaptcha' && cfg.siteKey) {
      await this.load(SCRIPTS.recaptcha + encodeURIComponent(cfg.siteKey));
    } else if (cfg.provider === 'turnstile' && cfg.siteKey) {
      await this.load(SCRIPTS.turnstile);
      if (!container.isConnected || !this.win.turnstile) return; // se salió del login mientras cargaba
      this.current = null;
      this.widgetId = this.win.turnstile.render(container, {
        sitekey: cfg.siteKey,
        action: ACTION,
        appearance: 'always',
        size: 'flexible', // ocupa el ancho del formulario
        theme: document.documentElement.dataset['theme'] === 'dark' ? 'dark' : 'light',
        language: 'es',
        'refresh-expired': 'auto', // el token vence a los 5 minutos: se renueva solo
        callback: (t: string) => this.onToken(t),
        'error-callback': () => this.onToken(null),
        'timeout-callback': () => this.onToken(null),
        'expired-callback': () => (this.current = null),
      });
    }
  }

  /** Quita el widget al salir del login. */
  detach(): void {
    if (this.widgetId && this.win.turnstile) this.win.turnstile.remove(this.widgetId);
    this.widgetId = null;
    this.current = null;
    this.settle(null);
  }

  /**
   * Token para un intento de login, o null si el proveedor es "none".
   * Rechaza si no se pudo obtener (script bloqueado, desafío no resuelto).
   */
  async token(): Promise<string | null> {
    const cfg = await firstValueFrom(this.config$);
    if (cfg.provider === 'none' || !cfg.siteKey) return null;

    if (cfg.provider === 'recaptcha') {
      const g = this.win.grecaptcha;
      if (!g) throw new Error('reCAPTCHA no cargó');
      return new Promise((resolve, reject) =>
        g.enterprise.ready(() => g.enterprise.execute(cfg.siteKey!, { action: ACTION }).then(resolve, reject)),
      );
    }

    const t = this.win.turnstile;
    if (!t || !this.widgetId) throw new Error('Turnstile no cargó');
    const id = this.widgetId;
    // Cada token sirve una vez: se usa el listo y se pide otro para el
    // siguiente intento (el widget vuelve a mostrar "Verificando...").
    const ready = this.current;
    if (ready) {
      this.current = null;
      t.reset(id);
      return ready;
    }
    // Aún verificando (o esperando el clic del modo Gestionado): se espera.
    this.settle(null); // un pedido anterior sin respuesta queda descartado
    return new Promise<string>((resolve, reject) => {
      const timer = setTimeout(() => this.settle(null), TOKEN_TIMEOUT_MS);
      this.pending = {
        resolve: (v) => (clearTimeout(timer), resolve(v)),
        reject: (e) => (clearTimeout(timer), reject(e)),
      };
    }).then((tok) => {
      this.current = null;
      t.reset(id);
      return tok;
    });
  }

  /** Respuesta del widget: se entrega al intento que espera o queda lista. */
  private onToken(token: string | null): void {
    if (this.pending) {
      this.settle(token);
    } else {
      this.current = token;
    }
  }

  private settle(token: string | null): void {
    const p = this.pending;
    this.pending = null;
    if (!p) return;
    if (token) p.resolve(token);
    else p.reject(new Error('captcha sin resolver'));
  }

  /** Carga un script una sola vez. */
  private load(src: string): Promise<void> {
    let p = this.scripts.get(src);
    if (!p) {
      p = new Promise<void>((resolve, reject) => {
        const s = document.createElement('script');
        s.src = src;
        s.async = true;
        s.onload = () => resolve();
        s.onerror = () => {
          this.scripts.delete(src); // se puede reintentar al volver al login
          reject(new Error('no cargó ' + src));
        };
        document.head.appendChild(s);
      });
      this.scripts.set(src, p);
    }
    return p;
  }
}
