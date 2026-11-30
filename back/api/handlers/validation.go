package handlers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"back/domain"
	"back/domain/inputs"
	"back/services"
	"back/store"
)

// Este archivo centraliza las validaciones de negocio de los handlers.
// A propósito convive con tres niveles:
//
//   - permisivo: categorías y textos libres;
//   - estándar: nombres y descripciones comerciales;
//   - estricto: buses, ventas, usuarios, instalaciones y mensajes.
//
// Así el template muestra distintas estrategias sin llenar cada handler de
// condicionales.

var (
	busTipos = []string{"BUS", "VAN", "MINIBUS", "MICROBUS"}
	monedas  = []string{"PEN", "USD"}
)

func validateBus(b domain.Bus) error {
	placa := strings.ToUpper(strings.TrimSpace(b.Placa))
	if err := services.StrictCode("placa", placa, 12); err != nil {
		return err
	}
	if err := services.StandardText("nombre", b.Nombre, 1, services.MaxShortText); err != nil {
		return err
	}
	if err := services.OptionalText("marca", b.Marca, 60); err != nil {
		return err
	}
	if err := services.OptionalText("modelo", b.Modelo, 60); err != nil {
		return err
	}
	if err := services.ValidateEnum("tipo", strings.ToUpper(b.Tipo), busTipos...); err != nil {
		return err
	}
	if err := services.ValidateIntRange("año", b.Anio, 1900, time.Now().Year()+1); err != nil {
		return err
	}
	if err := services.ValidateIntRange("capacidad", b.Capacidad, 1, 200); err != nil {
		return err
	}
	if err := services.ValidateNonNegative("precio", b.Precio); err != nil {
		return err
	}
	if err := services.ValidateNonNegative("peso", b.Peso); err != nil {
		return err
	}
	if err := services.OptionalText("color", b.Color, 40); err != nil {
		return err
	}
	if err := services.OptionalText("descripción", b.Descripcion, services.MaxLongText); err != nil {
		return err
	}
	if b.FechaCompra.IsZero() {
		return fmt.Errorf("el campo fecha_compra es obligatorio")
	}
	if b.FechaCompra.After(time.Now()) {
		return fmt.Errorf("fecha_compra no puede estar en el futuro")
	}
	if b.UltimoMantenimiento != nil {
		if b.UltimoMantenimiento.Before(b.FechaCompra) {
			return fmt.Errorf("ultimo_mantenimiento no puede ser anterior a fecha_compra")
		}
		if b.UltimoMantenimiento.After(time.Now()) {
			return fmt.Errorf("ultimo_mantenimiento no puede estar en el futuro")
		}
	}
	return nil
}

func validateCategoria(c domain.Categoria) error {
	// Nivel permisivo: solo se exige contenido y se limita el tamaño.
	if err := services.PermissiveText("nombre", c.Nombre, 150); err != nil {
		return err
	}
	return services.OptionalText("descripción", c.Descripcion, services.MaxLongText)
}

func validateProducto(p domain.Producto) error {
	if err := services.StandardText("nombre", p.Nombre, 1, 150); err != nil {
		return err
	}
	if err := services.OptionalText("descripción", p.Descripcion, services.MaxLongText); err != nil {
		return err
	}
	if err := services.ValidateNonNegative("precio", p.Precio); err != nil {
		return err
	}
	if err := services.ValidateIntRange("stock", p.Stock, 0, 1_000_000_000); err != nil {
		return err
	}
	if p.CategoriaID <= 0 {
		return fmt.Errorf("el campo categoria_id es obligatorio")
	}
	return nil
}

func validateInstalacion(i domain.Instalacion) error {
	if err := services.StandardText("nombre", i.Nombre, 1, 150); err != nil {
		return err
	}
	if err := services.ValidateEnum("tipo", i.Tipo, "CAMARA", "PANEL", "BANNER", "SENSOR", "ROUTER"); err != nil {
		return err
	}
	if err := services.ValidateEnum("estado", i.Estado,
		"ACTIVO", "INACTIVO", "MANTENIMIENTO", "MALOGRADO",
		"PENDIENTE_INSTALACION", "PENDIENTE_REPARACION"); err != nil {
		return err
	}
	if err := services.ValidateEnum("zona", i.Zona, "CENTRO", "NORTE", "SUR", "ESTE", "OESTE"); err != nil {
		return err
	}
	if err := services.ValidateLatitude("lat", i.Lat); err != nil {
		return err
	}
	if err := services.ValidateLongitude("lng", i.Lng); err != nil {
		return err
	}
	if err := services.OptionalText("dirección", i.Direccion, 255); err != nil {
		return err
	}
	if _, err := services.ValidateDate("fecha_instalacion", i.FechaInstalacion, true); err != nil {
		return err
	}
	if i.UltimaConexion != nil && *i.UltimaConexion != "" {
		if _, err := services.ValidateDateTime("ultima_conexion", *i.UltimaConexion, false); err != nil {
			return err
		}
	}
	if i.Serial != "" {
		if err := services.StrictCode("serial", strings.ToUpper(i.Serial), 64); err != nil {
			return err
		}
	}
	for field, value := range map[string]*string{
		"descripción": i.Descripcion,
		"fabricante":  i.Fabricante,
		"modelo":      i.Modelo,
		"instalador":  i.Instalador,
		"proveedor":   i.Proveedor,
		"firmware":    i.Firmware,
		"resolución":  i.Resolucion,
		"contenido":   i.Contenido,
		"contacto":    i.Contacto,
	} {
		if value != nil {
			if err := services.OptionalText(field, *value, services.MaxLongText); err != nil {
				return err
			}
		}
	}
	if i.IP != nil {
		if err := services.ValidateIP("IP", *i.IP); err != nil {
			return err
		}
	}
	if i.MAC != nil {
		if err := services.ValidateMAC("MAC", *i.MAC); err != nil {
			return err
		}
	}
	if i.Senal != nil {
		if err := services.ValidateFloatRange("señal", *i.Senal, 0, 100); err != nil {
			return err
		}
	}
	if i.Bateria != nil {
		if err := services.ValidateFloatRange("batería", *i.Bateria, 0, 100); err != nil {
			return err
		}
	}
	if i.Potencia != nil {
		if err := services.ValidateNonNegative("potencia", *i.Potencia); err != nil {
			return err
		}
	}
	return nil
}

func validateMensaje(input inputs.MensajeInput, now time.Time) (time.Time, error) {
	if err := services.ValidatePhone("teléfono", input.Telefono); err != nil {
		return time.Time{}, err
	}
	hora, err := services.ValidateDateTime("hora_desactivacion", input.HoraDesactivacion, true)
	if err != nil {
		return time.Time{}, err
	}
	if hora.Before(now.Add(-time.Minute)) {
		return time.Time{}, fmt.Errorf("hora_desactivacion debe ser la hora actual o una hora futura")
	}
	return hora, nil
}

func validateVenta(input inputs.VentaInput) error {
	if err := services.StandardText("cliente", input.ClienteNombre, 1, 200); err != nil {
		return err
	}
	if err := services.OptionalText("documento del cliente", input.ClienteDocumento, 30); err != nil {
		return err
	}
	if err := services.OptionalText("dirección del cliente", input.ClienteDireccion, 300); err != nil {
		return err
	}
	if err := services.OptionalText("observaciones", input.Observaciones, services.MaxLongText); err != nil {
		return err
	}
	if err := services.ValidateEnum("moneda", strings.ToUpper(strings.TrimSpace(input.Moneda)), monedas...); err != nil {
		return err
	}
	if _, err := services.ValidateDate("fecha", input.Fecha, false); err != nil {
		return err
	}
	if len(input.Items) == 0 {
		return fmt.Errorf("la venta debe tener al menos un item")
	}
	for index, item := range input.Items {
		prefix := fmt.Sprintf("item %d", index+1)
		if err := services.StandardText(prefix+" descripción", item.Descripcion, 1, 200); err != nil {
			return err
		}
		if err := services.ValidateFloatRange(prefix+" cantidad", item.Cantidad, 0.0001, 1_000_000); err != nil {
			return err
		}
		if err := services.ValidateNonNegative(prefix+" precio_unitario", item.PrecioUnitario); err != nil {
			return err
		}
		if err := services.ValidateNonNegative(prefix+" descuento", item.Descuento); err != nil {
			return err
		}
		base := item.Cantidad*item.PrecioUnitario - item.Descuento
		if base < 0 {
			return fmt.Errorf("%s: el descuento no puede superar el importe de la línea", prefix)
		}
		if err := services.ValidateTaxPercent(prefix+" impuesto_porcentaje", item.ImpuestoPorcentaje); err != nil {
			return err
		}
	}
	return nil
}

func validateUserCreate(input inputs.UserInput) error {
	if err := services.ValidateUsername("username", input.Username); err != nil {
		return err
	}
	if err := services.ValidateEmail("email", input.Email); err != nil {
		return err
	}
	return services.ValidatePasswordForUser(input.Username, input.Password)
}

func validateUserUpdate(input inputs.UserUpdateInput) error {
	if input.Username != nil {
		if err := services.ValidateUsername("username", *input.Username); err != nil {
			return err
		}
	}
	if input.Email != nil {
		if err := services.ValidateEmail("email", *input.Email); err != nil {
			return err
		}
	}
	if input.Password != nil && *input.Password != "" {
		username := ""
		if input.Username != nil {
			username = *input.Username
		}
		if err := services.ValidatePasswordForUser(username, *input.Password); err != nil {
			return err
		}
	}
	if input.Permisos != nil {
		for _, permission := range *input.Permisos {
			if strings.TrimSpace(permission) == "" {
				return fmt.Errorf("los permisos no pueden estar vacíos")
			}
		}
	}
	return nil
}

func validateVentaProductos(ctx context.Context, productos store.ProductoStore, items []inputs.VentaItemInput) error {
	for index, item := range items {
		if item.ProductoID == nil {
			continue
		}
		if _, err := productos.FindByID(ctx, *item.ProductoID); err != nil {
			return fmt.Errorf("item %d: el producto %d no existe", index+1, *item.ProductoID)
		}
	}
	return nil
}

func validateBusesDocumentParams(p services.BusesDocumentParams) error {
	if err := services.ValidateEnum("plantilla", p.Plantilla,
		"buses-a4-p", "buses-a4-l", "buses-mixto", "buses-dinamico"); err != nil {
		return err
	}
	if err := services.ValidateEnum("politica", p.Politica, "inmutable", "actualizable"); err != nil {
		return err
	}
	return validateDateRange("desde", "hasta", p.Desde, p.Hasta)
}

func validateVentaDocumentParams(p services.VentaDocumentParams) error {
	if err := services.ValidateEnum("plantilla", p.Plantilla,
		"venta-factura", "venta-ticket", "venta-nota"); err != nil {
		return err
	}
	return services.ValidateEnum("politica", p.Politica, "inmutable", "actualizable")
}

func validateBusTemplate(template string) error {
	if template == "" {
		return nil
	}
	return services.ValidateEnum("template", template,
		"buses-a4-p", "buses-a4-l", "buses-mixto", "buses-dinamico")
}

func validateVentaTemplate(template string) error {
	if template == "" {
		return nil
	}
	return services.ValidateEnum("template", template,
		"venta-factura", "venta-ticket", "venta-nota")
}

func validateDateRange(fieldDesde, fieldHasta, desde, hasta string) error {
	d, err := services.ValidateDate(fieldDesde, desde, false)
	if err != nil {
		return err
	}
	h, err := services.ValidateDate(fieldHasta, hasta, false)
	if err != nil {
		return err
	}
	if !d.IsZero() && !h.IsZero() && d.After(h) {
		return fmt.Errorf("%s no puede ser posterior a %s", fieldDesde, fieldHasta)
	}
	return nil
}
