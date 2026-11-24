package services

import (
	"fmt"
	"regexp"
	"strings"
)

// serieRe limita las series a caracteres seguros. Se usa en documentos y
// ventas porque la serie termina formando parte de nombres de archivo.
var serieRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{0,11}$`)

// NormalizeSerie valida y normaliza una serie. Si viene vacia usa def.
func NormalizeSerie(raw, def string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		s = strings.ToUpper(strings.TrimSpace(def))
	}
	if s == "" {
		return "", fmt.Errorf("la serie es obligatoria")
	}
	if !serieRe.MatchString(s) {
		return "", fmt.Errorf("serie invalida: solo se permiten letras, numeros, guion y guion bajo")
	}
	return s, nil
}
