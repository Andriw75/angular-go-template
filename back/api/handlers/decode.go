package handlers

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
)

// decodeJSON decodifica el cuerpo JSON de la petición y normaliza todos los
// campos de texto: elimina los espacios al inicio y al final.
//
// Los campos de contraseña se dejan intactos porque un espacio puede formar
// parte del secreto y recortarlo rompería credenciales existentes.
func decodeJSON(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return err
	}
	trimTextFields(reflect.ValueOf(dst))
	return nil
}

// trimTextFields recorre structs, punteros, interfaces y colecciones para
// normalizar cada string seteable que encuentre.
func trimTextFields(v reflect.Value) {
	if !v.IsValid() {
		return
	}

	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return
		}
		trimTextFields(v.Elem())
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			field := t.Field(i)
			if !field.IsExported() || isPasswordField(field.Name) {
				continue
			}
			trimTextFields(v.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			trimTextFields(v.Index(i))
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(strings.TrimSpace(v.String()))
		}
	}
}

// isPasswordField detecta contraseñas por nombre de campo (inglés/español)
// para no alterar su contenido.
func isPasswordField(name string) bool {
	lower := strings.ToLower(name)
	return strings.Contains(lower, "password") ||
		strings.Contains(lower, "contrasena") ||
		strings.Contains(lower, "contraseña")
}
