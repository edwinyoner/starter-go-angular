/**
 * Motivos por los que la API cierra una sesión (SessionEndReason del backend).
 * Llegan en el campo "code" de la respuesta 401 y la pantalla de login
 * muestra el mensaje correspondiente.
 */
export type SessionEndReason =
  | 'ACCOUNT_DISABLED'
  | 'ACCOUNT_DELETED'
  | 'EMAIL_CHANGED'
  | 'PASSWORD_CHANGED'
  | 'ROLE_REMOVED'
  | 'SESSION_EXPIRED'
  /** Motivos propios del panel (no vienen de la API). */
  | 'LOGGED_OUT'
  | 'OTHER_TAB'
  /** Inactividad (idle.ts): se cierra en silencio, sin mensaje en el login. */
  | 'IDLE';

const MESSAGES: Record<SessionEndReason, string> = {
  ACCOUNT_DISABLED: 'Tu usuario fue desactivado. Comunícate con el administrador.',
  ACCOUNT_DELETED: 'Tu usuario fue dado de baja. Comunícate con el administrador.',
  EMAIL_CHANGED: 'Tu correo de acceso fue cambiado. Verifica el nuevo correo e inicia sesión con él.',
  PASSWORD_CHANGED: 'Tu contraseña fue cambiada. Inicia sesión con la nueva.',
  ROLE_REMOVED: 'Ya no tienes el rol con el que iniciaste sesión. Vuelve a entrar con otro.',
  SESSION_EXPIRED: 'Tu sesión ha expirado. Por favor, inicia sesión nuevamente.',
  LOGGED_OUT: 'Cerraste sesión correctamente.',
  OTHER_TAB: 'La sesión se cerró en otra pestaña.',
  IDLE: '',
};

export function isSessionEndReason(v: unknown): v is SessionEndReason {
  return typeof v === 'string' && v in MESSAGES;
}

export function sessionEndMessage(reason: SessionEndReason): string {
  return MESSAGES[reason];
}

/** Motivos que no se muestran (ni van en la URL del login). */
export function isSilent(reason: SessionEndReason): boolean {
  return MESSAGES[reason] === '';
}

/** LOGGED_OUT es informativo; el resto son avisos. */
export function isVoluntary(reason: SessionEndReason): boolean {
  return reason === 'LOGGED_OUT';
}
