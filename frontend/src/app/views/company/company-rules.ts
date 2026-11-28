import { AbstractControl, ValidationErrors, ValidatorFn } from '@angular/forms';

/**
 * Reglas de la empresa, copia de las del backend (internal/company/domain.go).
 * Validar aquí marca el error al escribir, sin viajar a la API; la API valida
 * igual, porque el panel se puede saltar.
 *
 * Los patrones usan la bandera "u" para que \p{L} acepte tildes y ñ, igual
 * que en Go.
 */

/** Razón social y nombre comercial: "Winner Systems S.A.C." */
export const BUSINESS_NAME = /^[\p{L}\p{N}][\p{L}\p{N} .,&'"()/-]*$/u;
/** País, departamento, provincia y distrito: "San Juan de Lurigancho" */
export const PLACE_NAME = /^\p{L}[\p{L} .'-]*$/u;
/** Dirección fiscal: "Av. Arequipa 123, Of. 4°B" */
export const ADDRESS = /^[\p{L}\p{N}][\p{L}\p{N} .,#°º/()'-]*$/u;
/** Eslogan: texto libre sin < > ni caracteres de control. */
export const FREE_TEXT = /^[^\p{C}<>]*$/u;
const PHONE = /^\+?[0-9(][0-9 ()-]{5,19}$/;

/** Prefijos de RUC que asigna SUNAT: 10 persona natural, 20 jurídica, etc. */
const RUC_PREFIXES = ['10', '15', '16', '17', '20'];
const RUC_WEIGHTS = [5, 4, 3, 2, 7, 6, 5, 4, 3, 2];

/**
 * RUC de Perú: 11 dígitos, prefijo válido y dígito verificador (módulo 11 con
 * los pesos de SUNAT). Así se atrapa un dígito mal tipeado antes de guardar.
 */
export function validRuc(ruc: string): boolean {
  if (!/^\d{11}$/.test(ruc) || !RUC_PREFIXES.includes(ruc.slice(0, 2))) return false;
  const sum = RUC_WEIGHTS.reduce((acc, w, i) => acc + w * Number(ruc[i]), 0);
  let check = 11 - (sum % 11);
  if (check === 10) check = 0;
  else if (check === 11) check = 1;
  return check === Number(ruc[10]);
}

/** Correo con dominio que tenga punto ("a@b" no sirve para una empresa). */
export function validCompanyEmail(email: string): boolean {
  const at = email.lastIndexOf('@');
  const domain = email.slice(at + 1);
  return (
    email.length <= 255 &&
    /^[^\s@<>()[\],;:"]+@[^\s@<>()[\],;:"]+$/.test(email) &&
    domain.includes('.') &&
    !domain.endsWith('.') &&
    !domain.startsWith('.')
  );
}

/** Formato y, además, de 6 a 15 dígitos reales ("1-----" no es un teléfono). */
export function validPhone(phone: string): boolean {
  const digits = phone.replace(/\D/g, '').length;
  return PHONE.test(phone) && digits >= 6 && digits <= 15;
}

/** Dirección web completa con http(s) y un dominio con punto. */
export function validWebsite(url: string): boolean {
  try {
    const u = new URL(url);
    return (u.protocol === 'http:' || u.protocol === 'https:') && u.hostname.includes('.') && !u.hostname.endsWith('.');
  } catch {
    return false;
  }
}

/** Zona horaria IANA (America/Lima). El navegador conoce las mismas que Go. */
export function validTimezone(tz: string): boolean {
  if (!tz || tz === 'Local') return false;
  try {
    new Intl.DateTimeFormat('es', { timeZone: tz });
    return true;
  } catch {
    return false;
  }
}

/**
 * Validador de texto: largo (en caracteres reales, "Perú" son 4) y contenido.
 * Vacío no es error aquí: lo obligatorio se marca con Validators.required.
 * El error lleva el mensaje para mostrarlo tal cual bajo el campo.
 */
export function textRule(min: number, max: number, pattern: RegExp, message: string): ValidatorFn {
  return (c: AbstractControl): ValidationErrors | null => {
    const v = String(c.value ?? '').trim();
    if (!v) return null;
    const len = [...v].length;
    if (len < min || len > max) return { rule: `Entre ${min} y ${max} caracteres.` };
    return pattern.test(v) ? null : { rule: message };
  };
}

/** Convierte una función de validación en un ValidatorFn con su mensaje. */
export function checkRule(check: (v: string) => boolean, message: string): ValidatorFn {
  return (c: AbstractControl): ValidationErrors | null => {
    const v = String(c.value ?? '').trim();
    return !v || check(v) ? null : { rule: message };
  };
}

/** Mensaje del primer error de un control (servidor, obligatorio o regla). */
export function errorMessage(c: AbstractControl): string {
  const e = c.errors;
  if (e?.['server']) return e['server'];
  if (e?.['required']) return 'Es obligatorio.';
  if (e?.['rule']) return e['rule'];
  return 'Revisa este dato.';
}
