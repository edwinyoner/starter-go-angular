/**
 * Cierre de sesión por inactividad (decisión del proyecto: 15 minutos, sin
 * avisos ni mensajes).
 *
 * Por qué hace falta: el panel renueva el access token solo (y consulta
 * /users/me cada 10 s), así que sin esto una pestaña abierta en una PC
 * desatendida quedaría con la sesión viva indefinidamente.
 *
 * La última actividad se guarda en localStorage y no en memoria por dos
 * motivos:
 *   - Se comparte entre pestañas: trabajar en una mantiene vivas las demás.
 *   - Sobrevive a cerrar el navegador o suspender la PC: al volver, si pasó
 *     el tiempo, la sesión ya no se recupera (ver AuthService.restore).
 *
 * Cada proyecto puede ajustar IDLE_TIMEOUT_MS (p. ej. 5 minutos para un
 * cliente financiero, 30 para un ERP).
 */
export const IDLE_TIMEOUT_MS = 15 * 60_000;

const LAST_ACTIVITY_KEY = 'last_activity';

/** Registra actividad ahora (al iniciar sesión y al usar el panel). */
export function markActivity(now = Date.now()): void {
  localStorage.setItem(LAST_ACTIVITY_KEY, String(now));
}

/** Momento de la última actividad, o null si no hay registro. */
export function lastActivity(): number | null {
  const v = Number(localStorage.getItem(LAST_ACTIVITY_KEY));
  return Number.isFinite(v) && v > 0 ? v : null;
}

/**
 * ¿Pasó el tiempo de inactividad? Sin registro (sesión de una versión
 * anterior del panel) no se considera inactiva: se empieza a contar desde ya.
 */
export function isIdle(now = Date.now()): boolean {
  const last = lastActivity();
  return last !== null && now - last >= IDLE_TIMEOUT_MS;
}

export function clearActivity(): void {
  localStorage.removeItem(LAST_ACTIVITY_KEY);
}
