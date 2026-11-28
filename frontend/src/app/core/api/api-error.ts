import { HttpErrorResponse } from '@angular/common/http';

/** Forma uniforme de los errores de la API (platform/httpx en el backend). */
export interface ApiError {
  status: number;
  message: string;
  code?: string;
  validationErrors?: Record<string, string>;
}

/**
 * Convierte cualquier error de HttpClient en un ApiError con un mensaje
 * listo para mostrar. Así ninguna vista tiene que adivinar la forma del error.
 */
export function toApiError(err: unknown): ApiError {
  if (err instanceof HttpErrorResponse) {
    // status 0: el navegador ni siquiera obtuvo respuesta (API caída, sin red o CORS).
    if (err.status === 0) {
      return { status: 0, message: 'No se pudo conectar con el servidor. Revisa tu conexión e inténtalo de nuevo.' };
    }
    const body = err.error as Partial<ApiError> | null;
    if (body && typeof body === 'object' && typeof body.message === 'string') {
      return {
        status: err.status,
        message: body.message,
        code: body.code,
        validationErrors: body.validationErrors,
      };
    }
    if (err.status === 429) {
      return { status: 429, message: 'Demasiados intentos. Espera un momento e inténtalo de nuevo.' };
    }
    return { status: err.status, message: 'Ocurrió un error inesperado. Inténtalo de nuevo.' };
  }
  return { status: -1, message: 'Ocurrió un error inesperado. Inténtalo de nuevo.' };
}
