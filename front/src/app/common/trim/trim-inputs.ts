import { DOCUMENT } from '@angular/common';
import { EnvironmentProviders, inject, provideAppInitializer } from '@angular/core';

// Tipos de <input> cuyo valor es texto libre. Se excluyen password (el espacio
// puede ser parte del secreto), number/date/time (no admiten espacios) y
// checkbox/radio/file/color (no son texto).
const TRIMMABLE_INPUT_TYPES = new Set(['text', 'search', 'email', 'url', 'tel']);

/**
 * Registra un listener global de `focusout` para recortar los espacios de los
 * inputs y textareas en cuanto pierden el foco. Al asignar el valor recortado
 * se emite un evento `input` para que ngModel y los signals queden sincronizados.
 */
export function provideTrimInputs(): EnvironmentProviders {
  return provideAppInitializer(() => {
    const document = inject(DOCUMENT);
    document.addEventListener(
      'focusout',
      (event) => {
        trimInputElement(event.target);
      },
      true,
    );
  });
}

/**
 * Recorta in-place el valor del input/textarea indicado.
 *
 * @returns `true` si el valor cambió.
 */
export function trimInputElement(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLInputElement) && !(target instanceof HTMLTextAreaElement)) {
    return false;
  }

  const element = target;
  if (element.disabled || element.readOnly) {
    return false;
  }
  if (element instanceof HTMLInputElement && !TRIMMABLE_INPUT_TYPES.has(element.type)) {
    return false;
  }

  const value = element.value;
  const trimmed = value.trim();
  if (value === trimmed) {
    return false;
  }

  element.value = trimmed;
  element.dispatchEvent(new Event('input', { bubbles: true }));
  return true;
}
