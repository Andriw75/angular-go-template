package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"
)

type decodeTestNested struct {
	Valor string `json:"valor"`
}

type decodeTestInput struct {
	Texto           string            `json:"texto"`
	SinEspacios     string            `json:"sin_espacios"`
	Puntero         *string           `json:"puntero"`
	DoblePuntero    **string          `json:"doble_puntero"`
	Lista           []string          `json:"lista"`
	Anidado         decodeTestNested  `json:"anidado"`
	AnidadoPuntero  *decodeTestNested `json:"anidado_puntero"`
	Password        string            `json:"password"`
	CurrentPassword string            `json:"current_password"`
	NewPassword     *string           `json:"new_password"`
}

func TestDecodeJSONTrimsTextFields(t *testing.T) {
	body := `{
		"texto": "  hola mundo  ",
		"sin_espacios": "listo",
		"puntero": "  con puntero ",
		"doble_puntero": "  doble  ",
		"lista": [" uno ", "dos  "],
		"anidado": {"valor": "  anidado  "},
		"anidado_puntero": {"valor": "  puntero anidado  "},
		"password": "  secreto  ",
		"current_password": "  actual  ",
		"new_password": "  nueva  "
	}`

	var input decodeTestInput
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	if err := decodeJSON(r, &input); err != nil {
		t.Fatalf("decodeJSON: %v", err)
	}

	if input.Texto != "hola mundo" {
		t.Errorf("texto = %q, quiero %q", input.Texto, "hola mundo")
	}
	if input.SinEspacios != "listo" {
		t.Errorf("sin_espacios = %q, quiero %q", input.SinEspacios, "listo")
	}
	if input.Puntero == nil || *input.Puntero != "con puntero" {
		t.Errorf("puntero = %v, quiero %q", input.Puntero, "con puntero")
	}
	if input.DoblePuntero == nil || *input.DoblePuntero == nil || **input.DoblePuntero != "doble" {
		t.Errorf("doble_puntero = %v, quiero %q", input.DoblePuntero, "doble")
	}
	if len(input.Lista) != 2 || input.Lista[0] != "uno" || input.Lista[1] != "dos" {
		t.Errorf("lista = %v, quiero [uno dos]", input.Lista)
	}
	if input.Anidado.Valor != "anidado" {
		t.Errorf("anidado.valor = %q, quiero %q", input.Anidado.Valor, "anidado")
	}
	if input.AnidadoPuntero == nil || input.AnidadoPuntero.Valor != "puntero anidado" {
		t.Errorf("anidado_puntero = %v, quiero %q", input.AnidadoPuntero, "puntero anidado")
	}

	if input.Password != "  secreto  " {
		t.Errorf("password no debe recortarse: %q", input.Password)
	}
	if input.CurrentPassword != "  actual  " {
		t.Errorf("current_password no debe recortarse: %q", input.CurrentPassword)
	}
	if input.NewPassword == nil || *input.NewPassword != "  nueva  " {
		t.Errorf("new_password no debe recortarse: %v", input.NewPassword)
	}
}

func TestDecodeJSONInvalidBody(t *testing.T) {
	var input decodeTestInput
	r := httptest.NewRequest("POST", "/", strings.NewReader("{"))
	if err := decodeJSON(r, &input); err == nil {
		t.Fatal("se esperaba error con JSON inválido")
	}
}
