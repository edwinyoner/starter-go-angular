import { DOCUMENT, DestroyRef, Injectable, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Router } from '@angular/router';
import { EMPTY, catchError, exhaustMap, filter, fromEvent, merge, timer } from 'rxjs';

import { AuthService } from './auth.service';
import { CurrentUserService, samePermissions } from './current-user.service';

/** Cada cuánto se consulta GET /users/me con la sesión abierta. */
export const SESSION_SYNC_MS = 10_000;

/**
 * Sincronización de sesión, como en el panel de referencia: cada 10 s y al
 * volver a la pestaña se pide GET /users/me.
 *
 *   - Si un admin cambió los permisos del rol, el menú y los botones se
 *     actualizan solos, y la vista actual vuelve a pasar por su guard (si el
 *     permiso se perdió, se sale a "Sin permiso").
 *   - Si la sesión terminó (contraseña cambiada, usuario desactivado...), la
 *     API responde 401 con el motivo y el interceptor cierra la sesión.
 *
 * Los permisos NO van en el JWT, así que no hace falta renovar el token
 * cuando cambian (diferencia con la referencia).
 */
@Injectable({ providedIn: 'root' })
export class SessionSync {
  private readonly auth = inject(AuthService);
  private readonly currentUser = inject(CurrentUserService);
  private readonly router = inject(Router);
  private readonly document = inject(DOCUMENT);

  /** Se arranca desde el Shell: vive mientras el panel esté abierto. */
  start(destroyRef: DestroyRef): void {
    const visible$ = fromEvent(this.document, 'visibilitychange').pipe(
      filter(() => this.document.visibilityState === 'visible'),
    );
    merge(timer(SESSION_SYNC_MS, SESSION_SYNC_MS), visible$)
      .pipe(
        filter(() => this.document.visibilityState === 'visible' && this.currentUser.isLoggedIn()),
        // exhaustMap: si una consulta tarda, no se encolan más encima.
        exhaustMap(() => {
          const before = this.currentUser.user()?.activePermissions ?? [];
          return this.auth.loadMe().pipe(
            filter((u) => !samePermissions(before, u.activePermissions)),
            catchError(() => EMPTY),
          );
        }),
        takeUntilDestroyed(destroyRef),
      )
      .subscribe(() => {
        void this.router.navigateByUrl(this.router.url, { onSameUrlNavigation: 'reload' });
      });
  }
}
