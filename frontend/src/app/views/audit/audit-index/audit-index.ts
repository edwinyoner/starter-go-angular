import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { debounceTime, distinctUntilChanged, filter } from 'rxjs';

import { liveQuery } from '../../../shared/data/live-query';
import { PAGE_SIZES } from '../../../shared/data/page';
import { PageHeader } from '../../../shared/ui/page-header';
import { Pagination } from '../../../shared/ui/pagination';
import { AuditChanges } from '../audit-changes';
import { AuditLog, AuditQuery } from '../audit.models';
import { AuditService } from '../audit.service';
import { ACTIONS, ACTION_GROUPS, ENTITIES, actionInfo, actorLabel, browserLabel, changeRows, targetLabel } from '../audit-labels';

const AUDIT_PAGE_SIZE = 20;

/**
 * Auditoría (/audit, permiso audit.read): quién hizo qué, cuándo y desde
 * dónde. Solo lectura: el registro no se edita ni se borra.
 *
 *   - Lo más reciente primero (en un historial es lo natural); un clic en
 *     "Fecha" invierte el orden.
 *   - Filtros en la URL, como en las demás listas. ?entity=users&entityId=5
 *     muestra el historial de un registro (enlace "Ver los N" de su detalle).
 *   - Cada fila con cambios se despliega para ver el antes -> después.
 */
@Component({
  selector: 'app-audit-index',
  imports: [DatePipe, PageHeader, Pagination, AuditChanges],
  templateUrl: './audit-index.html',
  styleUrl: './audit-index.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AuditIndex {
  private readonly api = inject(AuditService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  protected readonly query = signal<AuditQuery>(this.fromUrl());
  protected readonly logs = liveQuery(this.query, (q) => this.api.list(q));
  protected readonly search = signal(this.query().search);
  /** Filas desplegadas (por id). */
  protected readonly open = signal<ReadonlySet<number>>(new Set());

  /** Acciones del filtro, agrupadas por su prefijo (user., role., ...). */
  protected readonly actionGroups = Object.entries(ACTION_GROUPS).map(([prefix, label]) => ({
    label,
    actions: Object.entries(ACTIONS)
      .filter(([key]) => key.startsWith(prefix + '.'))
      .map(([value, a]) => ({ value, label: a.label })),
  }));
  protected readonly entities = Object.entries(ENTITIES).map(([value, label]) => ({ value, label }));

  protected readonly info = actionInfo;
  protected readonly actor = actorLabel;
  protected readonly target = targetLabel;
  protected readonly browser = browserLabel;

  constructor() {
    toObservable(this.search)
      .pipe(
        debounceTime(300),
        distinctUntilChanged(),
        filter((s) => s !== this.query().search),
        takeUntilDestroyed(),
      )
      .subscribe((search) => this.patch({ search }));
  }

  protected patch(changes: Partial<AuditQuery>): void {
    const page = 'page' in changes ? changes.page! : 0;
    this.query.update((q) => ({ ...q, ...changes, page }));
    void this.router.navigate([], { queryParams: this.toUrl(this.query()), replaceUrl: true });
  }

  protected toggleOrder(): void {
    this.patch({ sortDirection: this.query().sortDirection === 'desc' ? 'asc' : 'desc' });
  }

  protected toggle(id: number): void {
    this.open.update((s) => {
      const next = new Set(s);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }

  /** "Nombres, Celular" o "3 cambios": resumen en la fila. */
  protected summary(l: AuditLog): string {
    const rows = changeRows(l.changes);
    if (!rows.length) return '';
    return rows.length <= 3 ? rows.map((r) => r.label).join(', ') : `${rows.length} campos`;
  }

  protected hasFilters(): boolean {
    const q = this.query();
    return !!(q.search || q.entity || q.entityId || q.action || q.from || q.to);
  }

  protected clear(): void {
    this.search.set('');
    this.patch({ search: '', entity: '', entityId: null, action: '', from: '', to: '' });
  }

  private fromUrl(): AuditQuery {
    const p = this.route.snapshot.queryParamMap;
    const int = (k: string) => {
      const n = Number(p.get(k));
      return p.has(k) && Number.isInteger(n) && n >= 0 ? n : null;
    };
    const day = (k: string) => (/^\d{4}-\d{2}-\d{2}$/.test(p.get(k) ?? '') ? p.get(k)! : '');
    const size = int('size');
    return {
      search: p.get('search') ?? '',
      entity: p.get('entity') ?? '',
      entityId: int('entityId') || null,
      action: p.get('action') ?? '',
      from: day('from'),
      to: day('to'),
      sortDirection: p.get('sortDirection') === 'asc' ? 'asc' : 'desc',
      page: int('page') ?? 0,
      size: size !== null && (PAGE_SIZES as readonly number[]).includes(size) ? size : AUDIT_PAGE_SIZE,
    };
  }

  private toUrl(q: AuditQuery): Record<string, string | number | null> {
    return {
      search: q.search || null,
      entity: q.entity || null,
      entityId: q.entityId,
      action: q.action || null,
      from: q.from || null,
      to: q.to || null,
      sortDirection: q.sortDirection === 'desc' ? null : q.sortDirection,
      page: q.page || null,
      size: q.size === AUDIT_PAGE_SIZE ? null : q.size,
    };
  }
}
