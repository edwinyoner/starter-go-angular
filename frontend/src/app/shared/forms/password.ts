/**
 * Genera una contraseña aleatoria que cumple la política del backend.
 *
 * Usa crypto.getRandomValues (aleatoriedad criptográfica), no Math.random:
 * esta contraseña protege una cuenta real hasta que el usuario la cambie.
 */
const LOWER = 'abcdefghijkmnopqrstuvwxyz'; // sin "l": se confunde con "1" al leerla en un correo
const UPPER = 'ABCDEFGHJKLMNPQRSTUVWXYZ'; // sin "I" ni "O"
const DIGITS = '23456789'; // sin "0" ni "1"
const SPECIAL = '@$!%*?&';
const ALL = LOWER + UPPER + DIGITS + SPECIAL;

export function generatePassword(length = 14): string {
  const pick = (set: string) => set[randomInt(set.length)];
  // Una de cada grupo garantiza la política; el resto, de cualquiera.
  const chars = [pick(LOWER), pick(UPPER), pick(DIGITS), pick(SPECIAL)];
  while (chars.length < length) chars.push(pick(ALL));
  // Mezcla (Fisher-Yates) para que los obligatorios no queden siempre al inicio.
  for (let i = chars.length - 1; i > 0; i--) {
    const j = randomInt(i + 1);
    [chars[i], chars[j]] = [chars[j], chars[i]];
  }
  return chars.join('');
}

/** Entero uniforme en [0, max), sin el sesgo de usar el módulo directamente. */
function randomInt(max: number): number {
  const limit = Math.floor(0x1_0000_0000 / max) * max;
  const buf = new Uint32Array(1);
  do {
    crypto.getRandomValues(buf);
  } while (buf[0] >= limit);
  return buf[0] % max;
}
