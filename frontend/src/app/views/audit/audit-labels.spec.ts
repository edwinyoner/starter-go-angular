import { actionInfo, actorLabel, browserLabel, changeRows, formatValue, targetLabel } from './audit-labels';
import { dayStart } from './audit.service';

describe('audit-labels', () => {
  it('antes y después legibles; los datos sueltos sin "antes"', () => {
    const rows = changeRows({
      first_name: ['Usuario', 'Anabel'],
      phone_number: [null, '987654321'],
      status: [false, true],
      roles: [['ADMIN'], ['ADMIN', 'CAJA']],
      permissions_added: ['roles.read', 'users.read'],
    });
    expect(rows).toEqual([
      { field: 'first_name', label: 'Nombres', before: 'Usuario', after: 'Anabel' },
      { field: 'phone_number', label: 'Celular', before: '—', after: '987654321' },
      { field: 'status', label: 'Estado', before: 'Inactivo', after: 'Activo' },
      { field: 'roles', label: 'Roles', before: 'ADMIN', after: 'ADMIN, CAJA' },
      { field: 'permissions_added', label: 'Permisos agregados', before: null, after: 'roles.read, users.read' },
    ]);
    expect(changeRows(null)).toEqual([]);
  });

  it('valores, acciones, registros y actores', () => {
    expect(formatValue('email_verified', false)).toBe('No');
    expect(formatValue('roles', [])).toBe('—');
    expect(actionInfo('user.update').label).toBe('Editó un usuario');
    expect(actionInfo('venta.anular').label).toBe('venta.anular');
    expect(targetLabel({ entity: 'users', entityId: 5 })).toBe('Usuario N.° 5');
    expect(targetLabel({ entity: 'company', entityId: 1 })).toBe('Empresa');
    expect(actorLabel({ actorName: null, actorEmail: null })).toBe('Sistema');
    expect(browserLabel('Mozilla/5.0 (Windows NT 10.0) AppleWebKit Chrome/140.0 Safari/537.36')).toBe('Chrome en Windows');
  });

  it('"hasta" incluye el día completo (inicio del día siguiente, hora local)', () => {
    expect(new Date(dayStart('2026-11-29')!).getDate()).toBe(29);
    expect(new Date(dayStart('2026-11-30', 1)!).getDate()).toBe(1);
    expect(dayStart('')).toBeNull();
  });
});
