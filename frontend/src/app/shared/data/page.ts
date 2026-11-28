import { HttpParams } from '@angular/common/http';

/** Respuesta paginada de la API (platform/pagination en el backend). */
export interface Page<T> {
  content: T[];
  pageNumber: number;
  pageSize: number;
  totalElements: number;
  totalPages: number;
}

export const PAGE_SIZES = [10, 20, 50, 100] as const;
export const DEFAULT_PAGE_SIZE = 20;

/**
 * Convierte un objeto de filtros en parámetros de URL, omitiendo los vacíos:
 * así "status: null" significa "sin filtrar" y no viaja como "status=null".
 */
export function toParams(query: object): HttpParams {
  let params = new HttpParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== null && value !== undefined && value !== '') {
      params = params.set(key, String(value));
    }
  }
  return params;
}
