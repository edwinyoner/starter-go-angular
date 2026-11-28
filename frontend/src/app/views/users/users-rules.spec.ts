import { describe, expect, it } from 'vitest';

import { User } from './users.models';
import { SELF_DELETE, noPermission, deleteBlockedReason, editBlockedReason, restoreBlockedReason } from './users-rules';

const user = (id: number, ...roles: string[]) =>
  ({ id, roles: roles.map((name, i) => ({ id: i + 1, name, displayName: name, description: null })) }) as unknown as User;

describe('users-rules', () => {
  const admin = user(2, 'GESTOR', 'ADMIN');
  const gestor = user(3, 'GESTOR');

  it('una cuenta con ADMIN (aunque sea uno de varios roles) solo la administra quien entró con ADMIN', () => {
    expect(editBlockedReason(admin, 1, 'GESTOR')).toBe(noPermission('editar'));
    expect(deleteBlockedReason(admin, 1, 'GESTOR')).toBe(noPermission('eliminar'));
    expect(restoreBlockedReason(admin, 'GESTOR')).toBe(noPermission('restaurar'));
    expect(editBlockedReason(admin, 1, 'ADMIN')).toBeNull();
    expect(deleteBlockedReason(admin, 1, 'ADMIN')).toBeNull();
  });

  it('las cuentas sin ADMIN siguen libres', () => {
    expect(editBlockedReason(gestor, 1, 'GESTOR')).toBeNull();
    expect(deleteBlockedReason(gestor, 1, 'GESTOR')).toBeNull();
  });

  it('uno mismo: se edita siempre, nunca se elimina', () => {
    expect(editBlockedReason(admin, 2, 'GESTOR')).toBeNull();
    expect(deleteBlockedReason(admin, 2, 'ADMIN')).toBe(SELF_DELETE);
  });
});
