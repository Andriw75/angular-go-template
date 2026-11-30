const SECRET_KEY = /(password|contrasena|contraseña)/i;

/**
 * Quita los espacios al inicio y al final de un texto.
 */
export function trimText(value: string): string {
  return value.trim();
}

/**
 * Recorre un objeto/array y recorta todos los strings que contenga.
 *
 * Los valores bajo claves de contraseña se dejan intactos: un espacio puede
 * formar parte del secreto y recortarlo rompería credenciales existentes.
 */
export function trimDeep<T>(value: T): T {
  if (typeof value === 'string') {
    return value.trim() as T;
  }

  if (Array.isArray(value)) {
    return value.map((item) => trimDeep(item)) as T;
  }

  if (value !== null && typeof value === 'object') {
    const prototype = Object.getPrototypeOf(value);
    // Solo clonamos objetos planos; instancias (Date, Blob, File...) pasan tal cual.
    if (prototype !== Object.prototype && prototype !== null) {
      return value;
    }

    const result: Record<string, unknown> = {};
    for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
      result[key] = SECRET_KEY.test(key) ? item : trimDeep(item);
    }
    return result as T;
  }

  return value;
}
