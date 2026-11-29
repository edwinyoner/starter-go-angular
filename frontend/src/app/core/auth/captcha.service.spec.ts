import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { CaptchaService } from './captcha.service';

describe('CaptchaService', () => {
  let captcha: CaptchaService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    captcha = TestBed.inject(CaptchaService);
    http = TestBed.inject(HttpTestingController);
  });

  const config = () => http.expectOne((r) => r.url.endsWith('/auth/captcha'));

  it('sin proveedor no pide token', async () => {
    const t = captcha.token();
    config().flush({ provider: 'none' });
    expect(await t).toBeNull();
  });

  it('si la configuración no responde, sigue sin captcha (la API decide)', async () => {
    const t = captcha.token();
    config().flush('caída', { status: 503, statusText: 'Service Unavailable' });
    expect(await t).toBeNull();
  });

  it('con proveedor pero sin su script cargado, rechaza en vez de enviar sin token', async () => {
    const t = captcha.token();
    config().flush({ provider: 'turnstile', siteKey: 'sitio' });
    await expect(t).rejects.toThrow();
  });

  it('la configuración se pide una sola vez', async () => {
    const a = captcha.token();
    config().flush({ provider: 'none' });
    await a;
    await captcha.token();
    http.expectNone((r) => r.url.endsWith('/auth/captcha'));
  });
});
