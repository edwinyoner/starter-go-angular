import { Injectable, computed, signal } from '@angular/core';

/** Rol tal como lo devuelve la API dentro del usuario. */
export interface UserRole {
  id: number;
  name: string;
  displayName: string;
  description: string | null;
}

/** Respuesta de GET /users/me: datos del usuario, rol activo y permisos actuales. */
export interface CurrentUser {
  id: number;
  firstName: string;
  lastName: string;
  fullName: string;
  email: string;
  phoneNumber: string | null;
  profilePicture: string | null;
  status: boolean;
  emailVerified: boolean;
  roles: UserRole[];
  activeRole: string;
  activePermissions: string[];
}

/**
 * ÚNICA fuente de datos y permisos del usuario actual, como en el panel de
 * referencia. Menú, guards y directiva de permisos leen de aquí; nadie más
 * guarda una copia.
 *
 * Usa signals: cuando la sincronización trae permisos nuevos, el menú y los
 * botones se recalculan solos, sin recargar la página.
 */
@Injectable({ providedIn: 'root' })
export class CurrentUserService {
  private readonly state = signal<CurrentUser | null>(null);

  readonly user = this.state.asReadonly();
  readonly isLoggedIn = computed(() => this.state() !== null);
  readonly activeRole = computed(() => this.state()?.activeRole ?? '');
  readonly fullName = computed(() => {
    const u = this.state();
    return u ? `${u.firstName} ${u.lastName}` : '';
  });
  readonly initials = computed(() => initialsOf(this.fullName()));
  private readonly permissions = computed(() => new Set(this.state()?.activePermissions ?? []));

  set(user: CurrentUser | null): void {
    this.state.set(user);
  }

  /** Tiene TODOS los permisos indicados. */
  has(...required: string[]): boolean {
    const own = this.permissions();
    return required.every((p) => own.has(p));
  }

  /** Tiene AL MENOS UNO de los permisos indicados. */
  hasAny(...required: string[]): boolean {
    const own = this.permissions();
    return required.some((p) => own.has(p));
  }
}

/** "Ana María Pérez" -> "AP" (primera y última palabra). */
export function initialsOf(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return '';
  const first = words[0][0];
  const last = words.length > 1 ? words[words.length - 1][0] : '';
  return (first + last).toUpperCase();
}

/** Mismos permisos, sin importar el orden. */
export function samePermissions(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) return false;
  const set = new Set(a);
  return b.every((p) => set.has(p));
}
