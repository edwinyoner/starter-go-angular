import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

import { environment } from '../../../environments/environment';
import { Page, toParams } from '../../shared/data/page';
import { AuditLog, AuditQuery } from './audit.models';

@Injectable({ providedIn: 'root' })
export class AuditService {
  private readonly http = inject(HttpClient);

  list(q: AuditQuery): Observable<Page<AuditLog>> {
    const { from, to, ...rest } = q;
    return this.http.get<Page<AuditLog>>(`${environment.apiUrl}/audit`, {
      params: toParams({ ...rest, from: dayStart(from), to: dayStart(to, 1) }),
    });
  }
}

/**
 * "2026-11-29" -> inicio de ese día en la hora LOCAL, en formato RFC 3339.
 * "Hasta" envía el inicio del día siguiente (la API usa [from, to)), así el
 * día elegido entra completo.
 */
export function dayStart(day: string, plusDays = 0): string | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return null;
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y, m - 1, d + plusDays).toISOString();
}
