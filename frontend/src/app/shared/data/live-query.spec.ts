import { HttpErrorResponse } from '@angular/common/http';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Observable, Subject } from 'rxjs';

import { passwordPolicy } from '../forms/validators';
import { generatePassword } from '../forms/password';
import { LiveQuery, liveQuery } from './live-query';

/** Componente mínimo: liveQuery necesita contexto de inyección. */
@Component({ template: '' })
class Host {
  readonly query = signal(1);
  pending: Subject<string>[] = [];
  readonly live: LiveQuery<string> = liveQuery(this.query, () => this.next(), 1000);

  private next(): Observable<string> {
    const s = new Subject<string>();
    this.pending.push(s);
    return s;
  }

  /** Responde la petición más reciente. */
  reply(value: string): void {
    const s = this.pending.at(-1)!;
    s.next(value);
    s.complete();
  }

  fail(status: number): void {
    this.pending.at(-1)!.error(new HttpErrorResponse({ status, error: { message: `error ${status}` } }));
  }
}

describe('liveQuery', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  // Con temporizadores falsos no se usa whenStable(): esperaría al intervalo
  // de refresco, que nunca termina. TestBed.tick() procesa los efectos ya.
  async function setup(): Promise<Host> {
    const fixture = TestBed.createComponent(Host);
    TestBed.tick();
    return fixture.componentInstance;
  }

  it('carga, y refresca en silencio sin volver a "cargando"', async () => {
    const h = await setup();
    expect(h.live.loading()).toBe(true);
    h.reply('v1');
    expect(h.live.data()).toBe('v1');
    expect(h.live.loading()).toBe(false);

    vi.advanceTimersByTime(1000);
    expect(h.pending.length).toBe(2);
    expect(h.live.loading()).toBe(false);
    h.reply('v2');
    expect(h.live.data()).toBe('v2');
  });

  it('un refresco silencioso sin red conserva los datos y no muestra error', async () => {
    const h = await setup();
    h.reply('v1');
    vi.advanceTimersByTime(1000);
    h.fail(0);
    expect(h.live.data()).toBe('v1');
    expect(h.live.error()).toBeNull();
  });

  it('un 404 en silencio sí se muestra (otro admin lo eliminó)', async () => {
    const h = await setup();
    h.reply('v1');
    vi.advanceTimersByTime(1000);
    h.fail(404);
    expect(h.live.error()?.status).toBe(404);
  });

  it('cambiar el filtro vuelve a cargar y reload() recarga ya', async () => {
    const h = await setup();
    h.reply('v1');
    h.query.set(2);
    TestBed.tick();
    expect(h.pending.length).toBe(2);
    expect(h.live.loading()).toBe(true);
    h.reply('filtrado');
    h.live.reload();
    expect(h.pending.length).toBe(3);
  });
});

describe('generatePassword', () => {
  it('siempre cumple la política del backend', () => {
    for (let i = 0; i < 300; i++) {
      const p = generatePassword();
      expect(passwordPolicy({ value: p } as never)).toBeNull();
      expect(p).toHaveLength(14);
    }
  });
});
