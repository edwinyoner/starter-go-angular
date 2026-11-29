/** Una fila de la auditoría (GET /audit). */
export interface AuditLog {
  id: number;
  occurredAt: string;
  actorId: number | null;
  actorEmail: string | null;
  /** Nombre ACTUAL de quien lo hizo (null si ya no existe o fue el sistema). */
  actorName: string | null;
  activeRole: string | null;
  action: string;
  entity: string;
  entityId: number | null;
  /** Campo -> [antes, después], o un dato suelto (permisos agregados...). */
  changes: Record<string, unknown> | null;
  ipAddress: string | null;
  userAgent: string | null;
}

export interface AuditQuery {
  search: string;
  entity: string;
  entityId: number | null;
  action: string;
  /** Días en formato yyyy-MM-dd (hora local), ambos incluidos. */
  from: string;
  to: string;
  sortDirection: 'asc' | 'desc';
  page: number;
  size: number;
}
