import { DOCUMENT, DestroyRef, Injectable, NgZone, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { filter, fromEvent, merge, throttleTime, timer } from 'rxjs';

import { AuthService } from './auth.service';
import { CurrentUserService } from './current-user.service';
import { isIdle, lastActivity, markActivity } from './idle';

/** Eventos que cuentan como actividad del usuario. */
const ACTIVITY_EVENTS = ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart', 'scroll'];

/** Cada cuánto se revisa si pasó el tiempo de inactividad. */
const CHECK_MS = 15_000;

/**
 * Vigila la actividad del usuario y cierra la sesión, sin aviso, tras
 * IDLE_TIMEOUT_MS sin usar el panel (ver idle.ts).
 *
 *   - La actividad se anota como mucho cada 5 s: un mousemove dispara decenas
 *     de eventos por segundo y no hace falta escribir en localStorage tanto.
 *   - Los eventos se escuchan fuera de Angular: no deben disparar detección
 *     de cambios.
 *   - Las consultas automáticas del panel (listas en vivo, /users/me) NO
 *     cuentan como actividad: solo lo que hace la persona.
 *   - Se revisa cada 15 s y al volver a la pestaña (tras suspender la PC los
 *     temporizadores se detienen; al despertar, la revisión lo detecta).
 */
@Injectable({ providedIn: 'root' })
export class IdleWatch {
  private readonly auth = inject(AuthService);
  private readonly currentUser = inject(CurrentUserService);
  private readonly zone = inject(NgZone);
  private readonly document = inject(DOCUMENT);

  /** Se arranca desde el Shell: vive mientras el panel esté abierto. */
  start(destroyRef: DestroyRef): void {
    // Sesión sin registro (abierta con una versión anterior del panel): se
    // empieza a contar desde ahora, si no nunca vencería.
    if (lastActivity() === null) markActivity();
    this.zone.runOutsideAngular(() => {
      merge(...ACTIVITY_EVENTS.map((e) => fromEvent(this.document, e, { capture: true, passive: true })))
        .pipe(throttleTime(5_000), takeUntilDestroyed(destroyRef))
        .subscribe(() => markActivity());

      const visible$ = fromEvent(this.document, 'visibilitychange').pipe(
        filter(() => this.document.visibilityState === 'visible'),
      );
      merge(timer(CHECK_MS, CHECK_MS), visible$)
        .pipe(
          filter(() => this.currentUser.isLoggedIn() && isIdle()),
          takeUntilDestroyed(destroyRef),
        )
        .subscribe(() => this.zone.run(() => this.auth.logoutIdle()));
    });
  }
}
