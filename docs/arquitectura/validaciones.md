# Validaciones de entrada

El template valida **en servidor** y usa tres perfiles distintos a propósito.
La idea no es imponer una sola regla, sino mostrar qué nivel de rigor encaja
con cada módulo. El frontend también recorta espacios y valida lo básico, pero
nunca es la última barrera.

## Perfiles

| Perfil | Qué exige | Dónde se usa | Implementación |
| --- | --- | --- | --- |
| **Permisivo** | Texto obligatorio, longitud máxima y sin caracteres de control. Admite saltos de línea y símbolos. | Categorías, descripciones, observaciones. | `services.PermissiveText`, `services.OptionalText` |
| **Estándar** | Texto obligatorio, longitud y sin caracteres de control. | Nombres de buses, productos, clientes, instalaciones. | `services.StandardText` |
| **Estricto** | Formato cerrado, enums, rangos numéricos, fechas, emails, teléfonos, IP/MAC. | Buses, ventas, usuarios, instalaciones, mensajes. | `services.StrictCode`, `StrictName`, `ValidateEnum`, `ValidateRange`, `ValidateDate`, etc. |
| **Estricto + contenido** | Extensión permitida y validación de *magic bytes*. | Archivos e imágenes. | `handlers/archivo.go`, `handlers/imagen.go` |

## Reglas por módulo

| Módulo | Nivel | Reglas principales |
| --- | --- | --- |
| Categorías | Permisivo | Nombre requerido, descripción libre con máximo. |
| Productos | Estándar | Nombre, descripción, precio ≥ 0, stock ≥ 0, categoría existente. |
| Buses | Estricto | Placa `ABC-123`, tipo del catálogo, año/capacidad en rango, fechas coherentes, importes ≥ 0. |
| Instalaciones | Estricto | Tipo/estado/zona del catálogo, lat/lng válidas, fecha, IP/MAC, porcentajes 0–100. |
| Mensajes | Estricto | Teléfono, fecha/hora válida y posterior a “ahora”. |
| Usuarios | Estricto | Username `[a-zA-Z0-9._-]{3,32}`, email, contraseña de 12+ caracteres. |
| Ventas | Estricto | Cliente, moneda, fecha, ítems con cantidad/precio/descuento/impuesto coherentes. |
| Documentos/reportes | Estricto | Series, plantillas, políticas y rangos de fecha permitidos. |

## Dónde está el código

- `back/services/validation.go`: helpers reutilizables (texto, email, teléfono,
  enums, rangos, fechas, IP, MAC).
- `back/api/handlers/validation.go`: reglas por entidad y validaciones que
  necesitan el estado final (por ejemplo, `ultimo_mantenimiento >= fecha_compra`).
- `back/api/handlers/decode.go`: recorte de espacios al decodificar JSON, sin
  tocar contraseñas.

## Convenciones

1. **Validar el estado final**, no solo el diff del `PUT`. En updates se aplica
   el cambio sobre la entidad existente y se valida el resultado.
2. **Errores de validación** se devuelven como `domain.Validation(...)` → HTTP
   `422` con `code: validation_error`.
3. **Campos opcionales**: `null` o cadena vacía limpian el valor; los helpers
   `OptionalText`/`ValidateDate(..., false)` lo permiten.
4. **Contraseñas**: no se recortan ni se registran. Límite de 72 bytes por
   bcrypt.
5. **Archivos**: la extensión no basta; se comprueba el contenido real.
6. **Frontend**: `provideTrimInputs()` y `trimBodyInterceptor` son comodidad,
   no sustituyen la validación del backend.
