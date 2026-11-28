import { IDLE_TIMEOUT_MS, clearActivity, isIdle, lastActivity, markActivity } from './idle';

describe('idle', () => {
  afterEach(() => clearActivity());

  it('sin registro no se considera inactivo', () => {
    clearActivity();
    expect(lastActivity()).toBeNull();
    expect(isIdle()).toBe(false);
  });

  it('vence justo al cumplirse el tiempo', () => {
    const t = 1_000_000;
    markActivity(t);
    expect(isIdle(t + IDLE_TIMEOUT_MS - 1)).toBe(false);
    expect(isIdle(t + IDLE_TIMEOUT_MS)).toBe(true);
  });

  it('nueva actividad reinicia la cuenta', () => {
    const t = 1_000_000;
    markActivity(t);
    markActivity(t + IDLE_TIMEOUT_MS - 1);
    expect(isIdle(t + IDLE_TIMEOUT_MS)).toBe(false);
  });

  it('un valor corrupto se ignora', () => {
    localStorage.setItem('last_activity', 'abc');
    expect(isIdle()).toBe(false);
  });
});
