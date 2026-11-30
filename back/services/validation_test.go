package services

import (
	"strings"
	"testing"
)

func TestPermissiveText(t *testing.T) {
	if err := PermissiveText("descripción", "  Hola <mundo>\nsegunda línea  ", 200); err != nil {
		t.Fatalf("texto permisivo válido rechazado: %v", err)
	}
	if err := PermissiveText("descripción", "   ", 200); err == nil {
		t.Fatal("se esperaba error para texto vacío")
	}
	if err := PermissiveText("descripción", strings.Repeat("a", 201), 200); err == nil {
		t.Fatal("se esperaba error por longitud")
	}
	if err := PermissiveText("descripción", "hola\x00mundo", 200); err == nil {
		t.Fatal("se esperaba error por carácter de control")
	}
}

func TestStandardText(t *testing.T) {
	if err := StandardText("nombre", "  Autobús Andino  ", 1, 120); err != nil {
		t.Fatalf("texto estándar válido rechazado: %v", err)
	}
	if err := StandardText("nombre", "hola\nmundo", 1, 120); err == nil {
		t.Fatal("se esperaba error por salto de línea")
	}
	if err := StandardText("nombre", "", 1, 120); err == nil {
		t.Fatal("se esperaba error por vacío")
	}
}

func TestStrictValidators(t *testing.T) {
	if err := StrictCode("placa", "ABC-123", 12); err != nil {
		t.Fatalf("placa válida rechazada: %v", err)
	}
	if err := StrictCode("placa", "abc-123", 12); err == nil {
		t.Fatal("se esperaba error para minúsculas")
	}
	if err := StrictCode("serie", "FAC/2026", 12); err == nil {
		t.Fatal("se esperaba error para barra")
	}
	if err := StrictName("nombre", "Cámara Óvalo & Cía.", 120); err != nil {
		t.Fatalf("nombre estricto válido rechazado: %v", err)
	}
	if err := StrictName("nombre", "<script>alert(1)</script>", 120); err == nil {
		t.Fatal("se esperaba error para HTML")
	}
	if err := StrictName("nombre", "hola\nmundo", 120); err == nil {
		t.Fatal("se esperaba error para salto de línea")
	}
	if err := ValidateUsername("username", "usuario_1"); err != nil {
		t.Fatalf("usuario válido rechazado: %v", err)
	}
	if err := ValidateUsername("username", "usuario con espacios"); err == nil {
		t.Fatal("se esperaba error para espacios")
	}
}

func TestEmailPhoneAndEnums(t *testing.T) {
	if err := ValidateEmail("email", "persona@example.com"); err != nil {
		t.Fatalf("email válido rechazado: %v", err)
	}
	if err := ValidateEmail("email", "persona@"); err == nil {
		t.Fatal("se esperaba error para email inválido")
	}
	if err := ValidatePhone("teléfono", "+51 999 888 777"); err != nil {
		t.Fatalf("teléfono válido rechazado: %v", err)
	}
	if err := ValidatePhone("teléfono", "abc"); err == nil {
		t.Fatal("se esperaba error para teléfono inválido")
	}
	if err := ValidateEnum("tipo", "BUS", "BUS", "VAN"); err != nil {
		t.Fatalf("enum válido rechazado: %v", err)
	}
	if err := ValidateEnum("tipo", "MOTO", "BUS", "VAN"); err == nil {
		t.Fatal("se esperaba error para enum inválido")
	}
}

func TestNumericAndDates(t *testing.T) {
	if err := ValidateIntRange("año", 2020, 1900, 2100); err != nil {
		t.Fatalf("rango válido rechazado: %v", err)
	}
	if err := ValidateIntRange("año", 1800, 1900, 2100); err == nil {
		t.Fatal("se esperaba error de rango")
	}
	if err := ValidateNonNegative("precio", 0); err != nil {
		t.Fatalf("precio cero rechazado: %v", err)
	}
	if err := ValidateNonNegative("precio", -1); err == nil {
		t.Fatal("se esperaba error para precio negativo")
	}
	if err := ValidateTaxPercent("impuesto", 18); err != nil {
		t.Fatalf("impuesto válido rechazado: %v", err)
	}
	if err := ValidateTaxPercent("impuesto", 101); err == nil {
		t.Fatal("se esperaba error para impuesto > 100")
	}
	if err := ValidateLatitude("lat", -12.05); err != nil {
		t.Fatalf("latitud válida rechazada: %v", err)
	}
	if err := ValidateLatitude("lat", 91); err == nil {
		t.Fatal("se esperaba error para latitud fuera de rango")
	}
	if _, err := ValidateDate("fecha", "2026-02-30", true); err == nil {
		t.Fatal("se esperaba error para fecha inexistente")
	}
	if _, err := ValidateDate("fecha", "", false); err != nil {
		t.Fatalf("fecha opcional vacía rechazada: %v", err)
	}
	if _, err := ValidateDateTime("hora", "2026-11-30T15:04", true); err != nil {
		t.Fatalf("datetime-local válido rechazado: %v", err)
	}
}
