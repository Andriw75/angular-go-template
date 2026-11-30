import { HttpInterceptorFn } from '@angular/common/http';
import { trimDeep } from '../common/trim/trim';

/**
 * Normaliza los cuerpos JSON antes de enviarlos: elimina los espacios al
 * inicio y al final de todos los strings (salvo contraseñas).
 *
 * Es una segunda barrera: el recorte visible ocurre al salir del campo, pero
 * esto cubre valores asignados por código o envíos sin blur.
 */
export const trimBodyInterceptor: HttpInterceptorFn = (req, next) => {
  const body = req.body;

  if (
    body === null ||
    body === undefined ||
    typeof body !== 'object' ||
    body instanceof FormData ||
    body instanceof Blob ||
    body instanceof ArrayBuffer ||
    ArrayBuffer.isView(body) ||
    body instanceof URLSearchParams
  ) {
    return next(req);
  }

  return next(req.clone({ body: trimDeep(body) }));
};
