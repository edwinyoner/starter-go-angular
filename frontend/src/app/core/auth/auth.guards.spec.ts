import { Component, provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { safeReturnUrl } from '../../shared/forms/validators';
import { CurrentUserService } from './current-user.service';
import { CurrentUser } from './auth.models';
import { authGuard, guestGuard, withPermissions } from './auth.guards';
import { HasPermission } from './has-permission.directive';

@Component({ template: 'vista' })
class Page {}

@Component({
  imports: [HasPermission],
  template: `<button *appHasPermission="'users.create'">Crear</button>`,
})
class WithButton {}

function user(permissions: string[]): CurrentUser {
  return {
    id: 1,
    firstName: 'Ana',
    lastName: 'Prueba',
    fullName: 'Ana Prueba',
    email: 'ana@test.local',
    phoneNumber: null,
    profilePicture: null,
    status: true,
    emailVerified: true,
    roles: [],
    activeRole: 'GESTOR',
    activePermissions: permissions,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  };
}

describe('auth.guards', () => {
  let currentUser: CurrentUserService;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        provideRouter([
          { path: 'login', component: Page, canActivate: [guestGuard] },
          { path: 'forbidden', component: Page },
          { path: 'dashboard', component: Page, canActivate: [authGuard] },
          withPermissions({ path: 'users', component: Page, canActivate: [authGuard] }, 'users.read'),
        ]),
      ],
    });
    currentUser = TestBed.inject(CurrentUserService);
  });

  it('sin sesión lleva al login recordando a dónde iba', async () => {
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/users?page=2');
    expect(TestBed.inject(Router).url).toBe('/login?returnUrl=%2Fusers%3Fpage%3D2');
  });

  it('con sesión, el login redirige al dashboard', async () => {
    currentUser.set(user([]));
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/login');
    expect(TestBed.inject(Router).url).toBe('/dashboard');
  });

  it('protege por permiso, no por rol', async () => {
    currentUser.set(user(['roles.read']));
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/users');
    expect(TestBed.inject(Router).url).toBe('/forbidden');

    currentUser.set(user(['users.read']));
    await harness.navigateByUrl('/users');
    expect(TestBed.inject(Router).url).toBe('/users');
  });

  it('la directiva muestra y oculta el botón en vivo', async () => {
    currentUser.set(user(['users.create']));
    const fixture = TestBed.createComponent(WithButton);
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('button')).not.toBeNull();

    currentUser.set(user([]));
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('button')).toBeNull();
  });

  it('safeReturnUrl solo acepta rutas internas', () => {
    expect(safeReturnUrl('/users?page=2')).toBe('/users?page=2');
    expect(safeReturnUrl('//malicioso.com')).toBeNull();
    expect(safeReturnUrl('/\\malicioso.com')).toBeNull();
    expect(safeReturnUrl('https://malicioso.com')).toBeNull();
    expect(safeReturnUrl(null)).toBeNull();
  });
});
