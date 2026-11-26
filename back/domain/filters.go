package domain

type BusFilters struct {
	Q      string
	Tipo   string
	Activo *bool
	Desde  string
	Hasta  string
}

type CategoriaFilters struct {
	Q      string
	Activo *bool
}

type ProductoFilters struct {
	Q           string
	CategoriaID int64
	Activo      *bool
}

type VentaFilters struct {
	Q      string
	Serie  string
	Estado string
	Desde  string
	Hasta  string
}

type DocumentoFilters struct {
	Q      string
	Tipo   string
	Serie  string
	Estado string
}
