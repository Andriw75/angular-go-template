package domain

import "time"

type VentaItem struct {
	ID                 int64
	VentaID            int64
	ProductoID         *int64
	Descripcion        string
	Cantidad           float64
	PrecioUnitario     Money
	Descuento          Money
	ImpuestoPorcentaje float64
	Subtotal           Money
	Impuesto           Money
	Total              Money
}

type Venta struct {
	ID               int64
	Serie            string
	Correlativo      int64
	Codigo           string
	ClienteNombre    string
	ClienteDocumento string
	ClienteDireccion string
	Fecha            time.Time
	Moneda           string
	Subtotal         Money
	Descuento        Money
	Impuesto         Money
	Total            Money
	Estado           string
	Observaciones    string
	UserID           int64
	CreadoEn         time.Time
	ActualizadoEn    time.Time
	Items            []VentaItem
}
