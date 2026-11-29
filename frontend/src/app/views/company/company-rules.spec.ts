import { FormControl } from '@angular/forms';

import {
  BUSINESS_NAME,
  PLACE_NAME,
  textRule,
  validCompanyEmail,
  validPhone,
  validRuc,
  validTimezone,
  validWebsite,
} from './company-rules';

// Mismos casos que backend/internal/company/domain_test.go: si una regla
// cambia en un lado y no en el otro, alguna de las dos pruebas falla.
describe('company-rules', () => {
  it('RUC: dígito verificador y prefijo', () => {
    expect(validRuc('20131312955')).toBe(true); // RUC real de SUNAT
    expect(validRuc('20131312954')).toBe(false); // verificador alterado
    expect(validRuc('30131312955')).toBe(false); // prefijo inexistente
    expect(validRuc('2013131295')).toBe(false); // 10 dígitos
    expect(validRuc('2013131295a')).toBe(false);
  });

  it('correo con dominio completo', () => {
    expect(validCompanyEmail('ventas@empresa.pe')).toBe(true);
    expect(validCompanyEmail('a@b')).toBe(false);
    expect(validCompanyEmail('a@empresa.')).toBe(false);
    expect(validCompanyEmail('sin-arroba.pe')).toBe(false);
  });

  it('teléfono: solo números, de 6 a 15 dígitos', () => {
    expect(validPhone('016123456')).toBe(true);
    expect(validPhone('987654321')).toBe(true);
    expect(validPhone('51987654321')).toBe(true);
    expect(validPhone('12345')).toBe(false);
    expect(validPhone('1234567890123456')).toBe(false);
    expect(validPhone('(01) 612-3456')).toBe(false);
    expect(validPhone('+51987654321')).toBe(false);
  });

  it('web y zona horaria', () => {
    expect(validWebsite('https://empresa.pe')).toBe(true);
    expect(validWebsite('ftp://empresa.pe')).toBe(false);
    expect(validWebsite('https://localhost')).toBe(false);
    expect(validTimezone('America/Lima')).toBe(true);
    expect(validTimezone('Marte/Olimpo')).toBe(false);
    expect(validTimezone('Local')).toBe(false);
  });

  it('textos: largo en caracteres y contenido', () => {
    const rule = textRule(3, 10, PLACE_NAME, 'solo letras');
    expect(rule(new FormControl('Perú'))).toBeNull(); // tilde aceptada
    expect(rule(new FormControl(''))).toBeNull(); // vacío lo decide required
    expect(rule(new FormControl('Lo'))?.['rule']).toContain('Entre 3 y 10');
    expect(rule(new FormControl('Lima 1'))?.['rule']).toBe('solo letras');
    expect(BUSINESS_NAME.test('Winner Systems S.A.C.')).toBe(true);
    expect(BUSINESS_NAME.test('<script>')).toBe(false);
  });
});
