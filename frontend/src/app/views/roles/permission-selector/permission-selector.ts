import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';

import { Permission } from '../../permissions/permissions.models';
import { PermissionGroup, actionLabel, groupByModule, matches } from '../../permissions/permission-groups';

/**
 * Selector de permisos de un rol, agrupado por módulo.
 *
 *   - El casillero del módulo marca o desmarca todo el módulo (queda a medias
 *     si solo hay algunos).
 *   - La búsqueda filtra por módulo, acción, código o descripción; "Marcar
 *     todos" respeta el filtro.
 *   - Regla anti-escalada (igual que el backend): quien no entró con ADMIN
 *     solo puede conceder permisos que él mismo tiene. Esos casilleros salen
 *     bloqueados, salvo que el rol ya los tuviera (conservarlos no es
 *     concederlos, y quitarlos siempre se puede).
 */
@Component({
  selector: 'app-permission-selector',
  templateUrl: './permission-selector.html',
  styleUrl: './permission-selector.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PermissionSelector {
  readonly catalog = input.required<Permission[]>();
  readonly selected = input.required<number[]>();
  readonly disabled = input(false);
  /** Nombres que quien edita puede conceder. null = todos (ADMIN activo). */
  readonly grantable = input<ReadonlySet<string> | null>(null);
  /** Permisos que el rol ya tenía al abrir el formulario. */
  readonly original = input<number[]>([]);
  readonly invalid = input(false);

  readonly selectedChange = output<number[]>();

  protected readonly search = signal('');
  protected readonly label = actionLabel;

  private readonly selectedSet = computed(() => new Set(this.selected()));
  private readonly originalSet = computed(() => new Set(this.original()));

  protected readonly groups = computed<PermissionGroup[]>(() =>
    groupByModule(this.catalog().filter((p) => matches(p, this.search()))),
  );
  protected readonly visibleCount = computed(() => this.groups().reduce((n, g) => n + g.permissions.length, 0));

  protected isSelected(p: Permission): boolean {
    return this.selectedSet().has(p.id);
  }

  /** No se puede marcar: no lo tiene quien edita y el rol no lo tenía. */
  protected isLocked(p: Permission): boolean {
    const allowed = this.grantable();
    return allowed !== null && !allowed.has(p.name) && !this.originalSet().has(p.id);
  }

  protected selectedIn(g: PermissionGroup): number {
    return g.permissions.filter((p) => this.isSelected(p)).length;
  }

  protected toggle(p: Permission): void {
    if (this.disabled() || this.isLocked(p)) return;
    const next = new Set(this.selectedSet());
    if (next.has(p.id)) next.delete(p.id);
    else next.add(p.id);
    this.emit(next);
  }

  /**
   * Módulo completo: si ya están todos los que se pueden marcar, los quita;
   * si no, los marca. Los bloqueados no se tocan.
   */
  protected toggleGroup(g: PermissionGroup): void {
    this.setMany(g.permissions, !this.allOn(g.permissions));
  }

  protected markVisible(): void {
    this.setMany(this.groups().flatMap((g) => g.permissions), true);
  }

  protected clearAll(): void {
    this.emit(new Set());
  }

  protected allOn(perms: Permission[]): boolean {
    const usable = perms.filter((p) => !this.isLocked(p));
    return usable.length > 0 && usable.every((p) => this.isSelected(p));
  }

  protected someOn(perms: Permission[]): boolean {
    const n = perms.filter((p) => this.isSelected(p)).length;
    return n > 0 && n < perms.length;
  }

  private setMany(perms: Permission[], on: boolean): void {
    if (this.disabled()) return;
    const next = new Set(this.selectedSet());
    for (const p of perms) {
      if (this.isLocked(p)) continue;
      if (on) next.add(p.id);
      else next.delete(p.id);
    }
    this.emit(next);
  }

  private emit(ids: Set<number>): void {
    // Se conserva el orden del catálogo: así comparar "antes y después" es estable.
    this.selectedChange.emit(this.catalog().filter((p) => ids.has(p.id)).map((p) => p.id));
  }
}
