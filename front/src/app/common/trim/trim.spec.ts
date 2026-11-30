import { describe, expect, it } from 'vitest';
import { trimDeep, trimText } from './trim';

describe('trimText', () => {
  it('quita espacios al inicio y al final', () => {
    expect(trimText('  hola mundo  ')).toBe('hola mundo');
    expect(trimText('\n\tdato\t')).toBe('dato');
    expect(trimText('sin-espacios')).toBe('sin-espacios');
  });
});

describe('trimDeep', () => {
  it('recorta strings en objetos anidados y arrays', () => {
    const result = trimDeep({
      nombre: '  Bus 01 ',
      anidado: { descripcion: '  texto  ' },
      lista: [' uno ', 'dos  '],
      numero: 3,
      nulo: null,
    });

    expect(result).toEqual({
      nombre: 'Bus 01',
      anidado: { descripcion: 'texto' },
      lista: ['uno', 'dos'],
      numero: 3,
      nulo: null,
    });
  });

  it('no recorta contraseñas', () => {
    const result = trimDeep({
      username: '  admin  ',
      password: '  secreto  ',
      current_password: '  actual  ',
      newPassword: '  nueva  ',
    });

    expect(result).toEqual({
      username: 'admin',
      password: '  secreto  ',
      current_password: '  actual  ',
      newPassword: '  nueva  ',
    });
  });

  it('respeta instancias que no son objetos planos', () => {
    const fecha = new Date('2026-01-01T00:00:00Z');
    const result = trimDeep({ fecha, texto: '  x  ' });
    expect(result.fecha).toBe(fecha);
    expect(result.texto).toBe('x');
  });
});
