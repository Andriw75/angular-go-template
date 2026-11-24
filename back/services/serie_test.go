package services

import "testing"

func TestNormalizeSerie(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		def     string
		want    string
		wantErr bool
	}{
		{name: "vacia usa default", raw: "", def: "BUS", want: "BUS"},
		{name: "minusculas", raw: "bus", def: "", want: "BUS"},
		{name: "guion y digito", raw: "f-01", def: "", want: "F-01"},
		{name: "traversal", raw: "../../public/x", def: "", wantErr: true},
		{name: "backslash", raw: `..\..\public\x`, def: "", wantErr: true},
		{name: "separador", raw: "A/B", def: "", wantErr: true},
		{name: "espacio", raw: "A B", def: "", wantErr: true},
		{name: "demasiado larga", raw: "ABCDEFGHIJKLM", def: "", wantErr: true},
		{name: "sin default", raw: "", def: "", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeSerie(tc.raw, tc.def)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("se esperaba error, se obtuvo %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got = %q, want = %q", got, tc.want)
			}
		})
	}
}
