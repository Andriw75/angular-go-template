package handlers

import (
	"testing"
	"time"

	"back/domain"
	"back/domain/inputs"
)

func TestValidateBus(t *testing.T) {
	valid := domain.Bus{
		Placa:       "ABC-123",
		Nombre:      "Bus Andino",
		Tipo:        "BUS",
		Anio:        2020,
		Capacidad:   40,
		FechaCompra: time.Now().AddDate(-1, 0, 0),
		Precio:      100000,
		Peso:        12.5,
	}
	if err := validateBus(valid); err != nil {
		t.Fatalf("bus válido rechazado: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*domain.Bus)
	}{
		{"placa inválida", func(b *domain.Bus) { b.Placa = "abc 123" }},
		{"tipo inválido", func(b *domain.Bus) { b.Tipo = "MOTO" }},
		{"año fuera de rango", func(b *domain.Bus) { b.Anio = 1800 }},
		{"capacidad cero", func(b *domain.Bus) { b.Capacidad = 0 }},
		{"precio negativo", func(b *domain.Bus) { b.Precio = -1 }},
		{"fecha futura", func(b *domain.Bus) { b.FechaCompra = time.Now().AddDate(0, 0, 1) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bus := valid
			tc.mutate(&bus)
			if err := validateBus(bus); err == nil {
				t.Fatal("se esperaba error de validación")
			}
		})
	}
}

func TestValidateVenta(t *testing.T) {
	valid := inputs.VentaInput{
		Serie:         "FAC",
		ClienteNombre: "Cliente de prueba",
		Moneda:        "PEN",
		Fecha:         "2026-11-30",
		Items: []inputs.VentaItemInput{{
			Descripcion:        "Producto",
			Cantidad:           2,
			PrecioUnitario:     10,
			Descuento:          1,
			ImpuestoPorcentaje: 18,
		}},
	}
	if err := validateVenta(valid); err != nil {
		t.Fatalf("venta válida rechazada: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*inputs.VentaInput)
	}{
		{"sin cliente", func(v *inputs.VentaInput) { v.ClienteNombre = "" }},
		{"moneda inválida", func(v *inputs.VentaInput) { v.Moneda = "EUR" }},
		{"fecha inválida", func(v *inputs.VentaInput) { v.Fecha = "30/11/2026" }},
		{"sin items", func(v *inputs.VentaInput) { v.Items = nil }},
		{"cantidad cero", func(v *inputs.VentaInput) { v.Items[0].Cantidad = 0 }},
		{"impuesto alto", func(v *inputs.VentaInput) { v.Items[0].ImpuestoPorcentaje = 101 }},
		{"descuento mayor", func(v *inputs.VentaInput) { v.Items[0].Descuento = 100 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			venta := valid
			venta.Items = append([]inputs.VentaItemInput(nil), valid.Items...)
			tc.mutate(&venta)
			if err := validateVenta(venta); err == nil {
				t.Fatal("se esperaba error de validación")
			}
		})
	}
}
