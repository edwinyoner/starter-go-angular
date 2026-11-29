import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { BRAND } from './brand';
import { BrandService } from './brand.service';

describe('BrandService', () => {
  let brand: BrandService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    brand = TestBed.inject(BrandService);
    http = TestBed.inject(HttpTestingController);
  });

  function load(tradeName: string, logoUrl: string | null = null, logoTrimmedUrl: string | null = null): void {
    brand.load().subscribe();
    http
      .expectOne((r) => r.url.endsWith('/company/public'))
      .flush({ tradeName, systemName: 'FlotaPro', tagline: 'x', initials: 'XX', logoUrl, logoTrimmedUrl });
    TestBed.tick(); // corre el effect del favicon
  }

  const favicon = () => document.querySelector<HTMLLinkElement>('link[rel~="icon"]')?.getAttribute('href');

  it('favicon: usa el logo y vuelve al de por defecto si se quita', () => {
    load('Mi Empresa', 'http://localhost:8080/uploads/company/logo-abc.png');
    expect(favicon()).toBe('http://localhost:8080/uploads/company/logo-abc.png');
    load('Mi Empresa', null);
    expect(favicon()).toBe('favicon.ico');
  });

  it('favicon: usa el logo original, no la copia recortada del login', () => {
    load('Mi Empresa', 'http://api/uploads/company/logo-abc.png', 'http://api/uploads/company/logo-abc-trim.png');
    expect(favicon()).toBe('http://api/uploads/company/logo-abc.png');
    expect(brand.brand().logoTrimmedUrl).toBe('http://api/uploads/company/logo-abc-trim.png');
  });

  it('sistema de un cliente: muestra "Desarrollado por"', () => {
    load('Mi Empresa');
    expect(brand.brand().name).toBe('Mi Empresa');
    expect(brand.brand().systemName).toBe('FlotaPro');
    expect(brand.credit()).toBe(BRAND.owner);
  });

  it('sistema de la misma empresa: no repite el nombre (mayúsculas y tildes no importan)', () => {
    load('WINNER  SYSTEMS');
    expect(brand.credit()).toBeNull();
  });

  it('si la API falla conserva la marca de respaldo', () => {
    brand.load().subscribe();
    http.expectOne((r) => r.url.endsWith('/company/public')).flush('', { status: 500, statusText: 'Error' });
    expect(brand.brand().name).toBe(BRAND.name);
    expect(brand.brand().systemName).toBe(BRAND.systemName);
  });
});
