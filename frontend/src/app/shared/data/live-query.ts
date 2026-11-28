import { DOCUMENT, DestroyRef, Signal, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { EMPTY, Observable, Subject, catchError, filter, fromEvent, map, merge, startWith, switchMap, tap, timer } from 'rxjs';

import { ApiError, toApiError } from '../../core/http/api-error';

/** Refresco silencioso de listas y detalles (como el panel de referencia). */
export const LIVE_REFRESH_MS = 5_000;

export interface LiveQuery<T> {
  /** Último dato recibido. Se conserva durante los refrescos silenciosos. */
  readonly data: Signal<T | undefined>;
  /** true solo en la primera carga o al cambiar los filtros (no en los silenciosos). */
  readonly loading: Signal<boolean>;
  readonly error: Signal<ApiError | null>;
  /** Recargar ya (p. ej. después de eliminar). */
  reload(): void;
}

/**
 * Carga datos y los mantiene al día sin que el usuario haga nada:
 *
 *   - Vuelve a cargar cuando cambia `query` (filtros, página, id).
 *   - Refresca en silencio cada 5 s y al volver a la pestaña, solo con la
 *     pestaña visible (una pestaña olvidada no consulta la API).
 *   - Un refresco silencioso que falla por la red NO borra lo que se ve: un
 *     corte de un segundo no debe vaciar la tabla. Solo 403/404 se muestran,
 *     porque significan que el dato ya no es accesible (lo eliminó otro admin).
 *
 * Por qué no httpResource: al fallar una recarga pasa a estado de error y
 * pierde el valor, justo lo que aquí se quiere evitar.
 *
 * Debe llamarse en el constructor o en un campo del componente.
 */
export function liveQuery<Q, T>(
  query: Signal<Q>,
  load: (q: Q) => Observable<T>,
  intervalMs = LIVE_REFRESH_MS,
): LiveQuery<T> {
  const document = inject(DOCUMENT);
  const destroyRef = inject(DestroyRef);
  const data = signal<T | undefined>(undefined);
  const loading = signal(true);
  const error = signal<ApiError | null>(null);
  const reload$ = new Subject<void>();
  const visible = () => document.visibilityState === 'visible';

  toObservable(query)
    .pipe(
      switchMap((q) => {
        loading.set(true);
        const silent$ = merge(
          timer(intervalMs, intervalMs).pipe(filter(visible)),
          fromEvent(document, 'visibilitychange').pipe(filter(visible)),
        ).pipe(map(() => true));
        const explicit$ = reload$.pipe(map(() => false));
        return merge(silent$, explicit$).pipe(
          startWith(false),
          // switchMap: si llega otro refresco, el anterior ya no importa.
          switchMap((silent) =>
            load(q).pipe(
              tap((value) => {
                data.set(value);
                error.set(null);
                loading.set(false);
              }),
              catchError((err: unknown) => {
                const e = toApiError(err);
                loading.set(false);
                if (!silent || e.status === 403 || e.status === 404) error.set(e);
                return EMPTY;
              }),
            ),
          ),
        );
      }),
      takeUntilDestroyed(destroyRef),
    )
    .subscribe();

  return { data: data.asReadonly(), loading: loading.asReadonly(), error: error.asReadonly(), reload: () => reload$.next() };
}

/** Atajo para datos que no dependen de filtros. */
export function liveQueryOnce<T>(load: () => Observable<T>, intervalMs = LIVE_REFRESH_MS): LiveQuery<T> {
  return liveQuery(signal(null), () => load(), intervalMs);
}
