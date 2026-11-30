package services

// Este archivo concentra validaciones reutilizables. El template usa tres
// niveles a propósito:
//
//   - Permisivo: texto libre, solo longitud y controles básicos.
//   - Estándar: obligatorio, longitud y sin caracteres de control.
//   - Estricto: formato cerrado (códigos, usuarios, teléfonos, enums, rangos).
//
// La idea es que cada módulo pueda elegir el nivel adecuado sin copiar reglas.

import (
	"fmt"
	"math"
	"net"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxShortText  = 120
	MaxMediumText = 255
	MaxLongText   = 2000
)

var (
	usernameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,32}$`)
	codeRe     = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]*$`)
	phoneRe    = regexp.MustCompile(`^\+?[0-9][0-9 ()\-]{5,19}$`)
	macRe      = regexp.MustCompile(`^([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}$`)
)

// PermissiveText valida texto libre. Recorta espacios, admite saltos de línea
// y solo limita la longitud. Útil para descripciones y observaciones.
func PermissiveText(field, value string, maxRunes int) error {
	return validateText(field, value, 1, maxRunes, true)
}

// OptionalText es como PermissiveText pero acepta cadena vacía.
func OptionalText(field, value string, maxRunes int) error {
	return validateText(field, value, 0, maxRunes, true)
}

// StandardText exige contenido y rechaza caracteres de control. Útil para
// nombres comerciales, clientes y campos de formulario normales.
func StandardText(field, value string, minRunes, maxRunes int) error {
	return validateText(field, value, minRunes, maxRunes, false)
}

// StrictCode exige mayúsculas, números, punto, guion o guion bajo. Pensado para
// placas, series y códigos que terminan en nombres de archivo o URLs.
func StrictCode(field, value string, maxRunes int) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("el campo %s es obligatorio", field)
	}
	if utf8.RuneCountInString(value) > maxRunes {
		return fmt.Errorf("el campo %s no puede superar %d caracteres", field, maxRunes)
	}
	if !codeRe.MatchString(value) {
		return fmt.Errorf("el campo %s solo admite mayúsculas, números, punto, guion y guion bajo", field)
	}
	return nil
}

// StrictName exige letras, números, espacios y puntuación común. Rechaza
// símbolos raros y caracteres de control.
func StrictName(field, value string, maxRunes int) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("el campo %s es obligatorio", field)
	}
	if utf8.RuneCountInString(value) > maxRunes {
		return fmt.Errorf("el campo %s no puede superar %d caracteres", field, maxRunes)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return fmt.Errorf("el campo %s contiene caracteres de control", field)
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			continue
		}
		switch r {
		case '.', ',', '&', '(', ')', '\'', '-', '/', '_':
			continue
		default:
			return fmt.Errorf("el campo %s contiene caracteres no permitidos", field)
		}
	}
	return nil
}

func validateText(field, value string, minRunes, maxRunes int, allowNewlines bool) error {
	value = strings.TrimSpace(value)
	count := utf8.RuneCountInString(value)
	if count < minRunes {
		return fmt.Errorf("el campo %s es obligatorio", field)
	}
	if count > maxRunes {
		return fmt.Errorf("el campo %s no puede superar %d caracteres", field, maxRunes)
	}
	for _, r := range value {
		if !unicode.IsControl(r) {
			continue
		}
		if allowNewlines && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		return fmt.Errorf("el campo %s contiene caracteres de control", field)
	}
	return nil
}

// ValidateUsername aplica una regla estricta y estable para evitar usuarios
// duplicados por mayúsculas, espacios o símbolos.
func ValidateUsername(field, value string) error {
	value = strings.TrimSpace(value)
	if !usernameRe.MatchString(value) {
		return fmt.Errorf("el campo %s debe tener entre 3 y 32 caracteres y solo admite letras, números, punto, guion y guion bajo", field)
	}
	return nil
}

func ValidateEmail(field, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("el campo %s es obligatorio", field)
	}
	if len(value) > 254 {
		return fmt.Errorf("el campo %s no puede superar 254 caracteres", field)
	}
	addr, err := mail.ParseAddress(value)
	if err != nil || !strings.EqualFold(addr.Address, value) || !strings.Contains(addr.Address, "@") {
		return fmt.Errorf("el campo %s no es un email válido", field)
	}
	return nil
}

func ValidatePhone(field, value string) error {
	value = strings.TrimSpace(value)
	if !phoneRe.MatchString(value) {
		return fmt.Errorf("el campo %s debe tener entre 6 y 20 caracteres y solo admite números, espacios, +, -, paréntesis", field)
	}
	return nil
}

func ValidateEnum(field, value string, allowed ...string) error {
	for _, item := range allowed {
		if value == item {
			return nil
		}
	}
	return fmt.Errorf("el campo %s tiene un valor no permitido: %q", field, value)
}

func ValidateIntRange(field string, value, min, max int) error {
	if value < min || value > max {
		return fmt.Errorf("el campo %s debe estar entre %d y %d", field, min, max)
	}
	return nil
}

func ValidateFloatRange(field string, value, min, max float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("el campo %s debe ser un número válido", field)
	}
	if value < min || value > max {
		return fmt.Errorf("el campo %s debe estar entre %.2f y %.2f", field, min, max)
	}
	return nil
}

func ValidateNonNegative(field string, value float64) error {
	return ValidateFloatRange(field, value, 0, 1e12)
}

func ValidateTaxPercent(field string, value float64) error {
	return ValidateFloatRange(field, value, 0, 100)
}

func ValidateLatitude(field string, value float64) error {
	return ValidateFloatRange(field, value, -90, 90)
}

func ValidateLongitude(field string, value float64) error {
	return ValidateFloatRange(field, value, -180, 180)
}

// ValidateDate exige YYYY-MM-DD. Si no es obligatorio, una cadena vacía es
// válida y devuelve cero.
func ValidateDate(field, value string, required bool) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if required {
			return time.Time{}, fmt.Errorf("el campo %s es obligatorio", field)
		}
		return time.Time{}, nil
	}
	t, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, fmt.Errorf("el campo %s debe usar el formato YYYY-MM-DD", field)
	}
	return t, nil
}

// ValidateDateTime admite RFC3339 y el formato que envía <input type="datetime-local">.
func ValidateDateTime(field, value string, required bool) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if required {
			return time.Time{}, fmt.Errorf("el campo %s es obligatorio", field)
		}
		return time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("el campo %s debe ser una fecha y hora válida", field)
}

func ValidateIP(field, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if net.ParseIP(value) == nil {
		return fmt.Errorf("el campo %s no es una IP válida", field)
	}
	return nil
}

func ValidateMAC(field, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if !macRe.MatchString(value) {
		return fmt.Errorf("el campo %s no es una MAC válida", field)
	}
	return nil
}
