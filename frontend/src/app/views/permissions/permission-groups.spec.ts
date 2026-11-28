import { actionLabel, groupByModule, matches } from './permission-groups';
import { Permission } from './permissions.models';

const p = (id: number, name: string, description: string | null = null): Permission => ({
  id,
  name,
  description,
  module: name.split('.')[0],
});

describe('groupByModule', () => {
  it('ordena módulos conocidos primero y las acciones en orden fijo', () => {
    const groups = groupByModule([
      p(1, 'roles.delete'),
      p(2, 'productos.create'),
      p(3, 'users.restore'),
      p(4, 'users.read'),
      p(5, 'users.create'),
      p(6, 'roles.read'),
    ]);
    expect(groups.map((g) => g.module)).toEqual(['users', 'roles', 'productos']);
    expect(groups[0].permissions.map((x) => x.name)).toEqual(['users.read', 'users.create', 'users.restore']);
  });

  it('un módulo nuevo sin configurar igual se muestra, con nombre legible', () => {
    const [g] = groupByModule([p(1, 'tipos_pago.read')]);
    expect(g.label).toBe('Tipos pago');
    expect(g.icon).toContain('fa-folder-open');
  });
});

describe('matches', () => {
  const perm = p(1, 'users.delete', 'Eliminar usuarios del sistema');

  it('busca sin tildes ni mayúsculas en módulo, acción, código y descripción', () => {
    expect(matches(perm, 'USUARIOS')).toBe(true);
    expect(matches(perm, 'eliminar')).toBe(true);
    expect(matches(perm, 'users.delete')).toBe(true);
    expect(matches(perm, 'usuarios eliminar')).toBe(true);
    expect(matches(perm, 'roles')).toBe(false);
  });

  it('etiqueta de acción desconocida queda legible', () => {
    expect(actionLabel({ name: 'reports.bulk-export' })).toBe('bulk export');
  });
});
