import { AbstractControl, ValidationErrors, ValidatorFn } from '@angular/forms';

/**
 * Misma política que el backend (platform/password/policy.go): de 8 a 72
 * caracteres, con mayúscula, minúscula, número y un carácter de @$!%*?&,
 * sin otros caracteres. Validar aquí evita un viaje a la API; la API valida
 * igual, porque el frontend se puede saltar.
 */
export const PASSWORD_POLICY_MESSAGE =
  'De 8 a 72 caracteres, con mayúscula, minúscula, número y un carácter especial (@$!%*?&).';
const PASSWORD_PATTERN = /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[@$!%*?&])[A-Za-z\d@$!%*?&]{8,72}$/;

export const passwordPolicy: ValidatorFn = (c: AbstractControl): ValidationErrors | null =>
  !c.value || PASSWORD_PATTERN.test(c.value) ? null : { passwordPolicy: true };

/** En un FormGroup: el campo `confirm` debe ser igual a `field`. */
export function matchFields(field: string, confirm: string): ValidatorFn {
  return (group: AbstractControl): ValidationErrors | null => {
    const a = group.get(field)?.value;
    const b = group.get(confirm)?.value;
    return a && b && a !== b ? { mismatch: true } : null;
  };
}

/**
 * Copia los errores de validación de la API (validationErrors: campo ->
 * mensaje) a los controles del formulario, para mostrarlos bajo cada campo.
 * Devuelve true si alguno coincidió con un campo del formulario.
 */
export function applyServerErrors(form: AbstractControl, errors: Record<string, string> | undefined): boolean {
  let applied = false;
  for (const [field, message] of Object.entries(errors ?? {})) {
    const control = form.get(field);
    if (control) {
      control.setErrors({ ...control.errors, server: message });
      control.markAsTouched();
      applied = true;
    }
  }
  return applied;
}

/** Devuelve el retorno solo si es una ruta interna (evita redirigir a otro sitio). */
export function safeReturnUrl(url: unknown): string | null {
  return typeof url === 'string' && url.startsWith('/') && !url.startsWith('//') && !url.startsWith('/\\')
    ? url
    : null;
}
