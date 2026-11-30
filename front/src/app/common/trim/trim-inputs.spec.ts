import { describe, expect, it, vi } from 'vitest';
import { trimInputElement } from './trim-inputs';

function makeInput(type = 'text'): HTMLInputElement {
  const input = document.createElement('input');
  input.type = type;
  input.value = '  valor  ';
  document.body.appendChild(input);
  return input;
}

describe('trimInputElement', () => {
  it('recorta un input de texto y emite input', () => {
    const input = makeInput();
    const listener = vi.fn();
    input.addEventListener('input', listener);

    expect(trimInputElement(input)).toBe(true);
    expect(input.value).toBe('valor');
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it('recorta un textarea', () => {
    const textarea = document.createElement('textarea');
    textarea.value = '  descripción  ';
    document.body.appendChild(textarea);

    expect(trimInputElement(textarea)).toBe(true);
    expect(textarea.value).toBe('descripción');
  });

  it('no toca password, number, checkbox ni campos deshabilitados', () => {
    const password = makeInput('password');
    const number = makeInput('number');
    const checkbox = makeInput('checkbox');

    expect(trimInputElement(password)).toBe(false);
    expect(trimInputElement(number)).toBe(false);
    expect(trimInputElement(checkbox)).toBe(false);
    expect(password.value).toBe('  valor  ');

    const disabled = makeInput();
    disabled.disabled = true;
    expect(trimInputElement(disabled)).toBe(false);
    expect(disabled.value).toBe('  valor  ');
  });

  it('no emite eventos si no hay nada que recortar', () => {
    const input = makeInput();
    input.value = 'limpio';
    const listener = vi.fn();
    input.addEventListener('input', listener);

    expect(trimInputElement(input)).toBe(false);
    expect(listener).not.toHaveBeenCalled();
  });

  it('ignora elementos que no son inputs', () => {
    const div = document.createElement('div');
    expect(trimInputElement(div)).toBe(false);
    expect(trimInputElement(null)).toBe(false);
  });
});
