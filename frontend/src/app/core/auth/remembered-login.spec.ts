import { readRememberedLogin, rememberRole, saveRememberedLogin } from './remembered-login';

describe('remembered-login', () => {
  afterEach(() => localStorage.clear());

  it('al cambiar de perfil actualiza el perfil recordado de esa cuenta', () => {
    saveRememberedLogin({ email: 'Ana@Test.local', role: 'ADMIN' });
    rememberRole('ana@test.local', 'SUPERVISOR');
    expect(readRememberedLogin()).toEqual({ email: 'Ana@Test.local', role: 'SUPERVISOR' });
  });

  it('sin "Recordarme" no empieza a recordar nada', () => {
    rememberRole('ana@test.local', 'SUPERVISOR');
    expect(readRememberedLogin()).toBeNull();
  });

  it('no toca lo recordado de otra cuenta', () => {
    saveRememberedLogin({ email: 'beto@test.local', role: 'ADMIN' });
    rememberRole('ana@test.local', 'SUPERVISOR');
    expect(readRememberedLogin()).toEqual({ email: 'beto@test.local', role: 'ADMIN' });
  });

  it('un valor dañado se ignora', () => {
    localStorage.setItem('login_remembered', '{no es json');
    expect(readRememberedLogin()).toBeNull();
  });
});
