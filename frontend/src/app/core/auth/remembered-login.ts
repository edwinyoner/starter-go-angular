/**
 * Con "Recordarme" el formulario de login recuerda el correo y el perfil en
 * este navegador (nunca la contraseña). Al ingresar sin marcarlo se olvidan.
 *
 * Vive en core/auth porque lo usan el login y el cambio de perfil: si el
 * usuario cambia de perfil dentro del panel, la próxima vez el login le
 * propone el último que usó.
 */
const REMEMBERED_KEY = 'login_remembered';

export type RememberedLogin = { email: string; role: string };

export function readRememberedLogin(): RememberedLogin | null {
  try {
    const v = JSON.parse(localStorage.getItem(REMEMBERED_KEY) ?? 'null') as Partial<RememberedLogin> | null;
    return typeof v?.email === 'string' && typeof v.role === 'string' ? { email: v.email, role: v.role } : null;
  } catch {
    return null; // valor dañado: se ignora
  }
}

export function saveRememberedLogin(v: RememberedLogin): void {
  localStorage.setItem(REMEMBERED_KEY, JSON.stringify(v));
}

export function forgetRememberedLogin(): void {
  localStorage.removeItem(REMEMBERED_KEY);
}

/** Cambio de perfil: solo actualiza el perfil si ya se recordaba esa cuenta. */
export function rememberRole(email: string, role: string): void {
  const v = readRememberedLogin();
  if (v && v.email.toLowerCase() === email.toLowerCase()) saveRememberedLogin({ email: v.email, role });
}
