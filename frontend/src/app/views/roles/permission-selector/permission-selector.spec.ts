import { TestBed } from '@angular/core/testing';

import { Permission } from '../../permissions/permissions.models';
import { PermissionSelector } from './permission-selector';

const catalog: Permission[] = [
  { id: 1, name: 'users.read', description: null, module: 'users' },
  { id: 2, name: 'users.create', description: null, module: 'users' },
  { id: 3, name: 'roles.read', description: null, module: 'roles' },
  { id: 4, name: 'roles.update', description: null, module: 'roles' },
];

function setup(inputs: { selected?: number[]; grantable?: Set<string> | null; original?: number[] }) {
  const fixture = TestBed.createComponent(PermissionSelector);
  fixture.componentRef.setInput('catalog', catalog);
  fixture.componentRef.setInput('selected', inputs.selected ?? []);
  fixture.componentRef.setInput('grantable', inputs.grantable ?? null);
  fixture.componentRef.setInput('original', inputs.original ?? []);
  fixture.detectChanges();
  const emitted: number[][] = [];
  fixture.componentInstance.selectedChange.subscribe((ids) => emitted.push(ids));
  const el = fixture.nativeElement as HTMLElement;
  const box = (name: string) => el.querySelector<HTMLInputElement>(`input[data-perm="${name}"]`)!;
  return { fixture, emitted, el, box };
}

describe('PermissionSelector', () => {
  it('con ADMIN activo todo se puede marcar', () => {
    const { el, emitted } = setup({});
    el.querySelectorAll<HTMLButtonElement>('.toolbar button')[0].click(); // Marcar todos
    expect(emitted.at(-1)).toEqual([1, 2, 3, 4]);
  });

  it('sin ADMIN: bloquea lo que no tengo, salvo lo que el rol ya tenía', () => {
    const { box, el, emitted } = setup({ grantable: new Set(['users.read', 'roles.read']), original: [4], selected: [4] });
    expect(box('users.create').disabled).toBe(true);
    expect(box('users.read').disabled).toBe(false);
    // roles.update no lo tengo, pero el rol ya lo tenía: se puede conservar o quitar.
    expect(box('roles.update').disabled).toBe(false);

    el.querySelectorAll<HTMLButtonElement>('.toolbar button')[0].click();
    expect(emitted.at(-1)).toEqual([1, 3, 4]); // users.create no entra
  });

  it('el casillero del módulo marca y luego desmarca el módulo entero', () => {
    const { el, emitted, fixture } = setup({ selected: [1] });
    const moduleBox = el.querySelector<HTMLInputElement>('legend input')!;
    expect(moduleBox.indeterminate).toBe(true);
    moduleBox.click();
    expect(emitted.at(-1)).toEqual([1, 2]);

    fixture.componentRef.setInput('selected', [1, 2]);
    fixture.detectChanges();
    el.querySelector<HTMLInputElement>('legend input')!.click();
    expect(emitted.at(-1)).toEqual([]);
  });

  it('la búsqueda limita "Marcar resultados"', () => {
    const { el, emitted, fixture } = setup({});
    const search = el.querySelector<HTMLInputElement>('input[type=search]')!;
    search.value = 'roles';
    search.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(el.querySelectorAll('fieldset').length).toBe(1);
    el.querySelectorAll<HTMLButtonElement>('.toolbar button')[0].click();
    expect(emitted.at(-1)).toEqual([3, 4]);
  });
});
