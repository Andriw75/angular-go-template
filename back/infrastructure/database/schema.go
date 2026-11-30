package database

import "fmt"

func schema(d Dialect) []string {
	pk := d.AutoIncrementPK()
	flt := d.FloatType()
	money := "BIGINT" // céntimos, no coma flotante

	stmts := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS permissions (
			id %s,
			nombre TEXT NOT NULL UNIQUE,
			descripcion TEXT NOT NULL DEFAULT ''
		)`, pk),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS users (
			id %s,
			username TEXT NOT NULL UNIQUE,
			email TEXT NOT NULL,
			password TEXT NOT NULL,
			activo INTEGER NOT NULL DEFAULT 1,
			must_change_password INTEGER NOT NULL DEFAULT 0,
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL
		)`, pk),

		`CREATE TABLE IF NOT EXISTS user_permissions (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			permission_id BIGINT NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
			PRIMARY KEY (user_id, permission_id)
		)`,

		`CREATE INDEX IF NOT EXISTS idx_user_permissions_permission ON user_permissions (permission_id)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS buses (
			id %s,
			placa TEXT NOT NULL,
			nombre TEXT NOT NULL,
			marca TEXT NOT NULL DEFAULT '',
			modelo TEXT NOT NULL DEFAULT '',
			anio INTEGER NOT NULL DEFAULT 0,
			capacidad INTEGER NOT NULL DEFAULT 0,
			tipo TEXT NOT NULL DEFAULT '',
			activo INTEGER NOT NULL DEFAULT 1,
			fecha_compra TEXT NOT NULL,
			ultimo_mantenimiento TEXT,
			precio %s NOT NULL DEFAULT 0,
			peso %s NOT NULL DEFAULT 0,
			color TEXT NOT NULL DEFAULT '',
			descripcion TEXT NOT NULL DEFAULT '',
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL
		)`, pk, money, flt),

		`CREATE INDEX IF NOT EXISTS idx_buses_activo_tipo ON buses (activo, tipo)`,
		`CREATE INDEX IF NOT EXISTS idx_buses_fecha_compra ON buses (fecha_compra)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS mensajes_pendientes (
			id %s,
			telefono TEXT NOT NULL,
			hora_solicitada TEXT NOT NULL,
			hora_desactivacion TEXT NOT NULL,
			usuario_acargo TEXT,
			hora_usuario_asignado TEXT,
			estado TEXT NOT NULL DEFAULT 'pendiente',
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL
		)`, pk),

		`CREATE INDEX IF NOT EXISTS idx_mensajes_estado_telefono ON mensajes_pendientes (estado, telefono)`,
		`CREATE INDEX IF NOT EXISTS idx_mensajes_hora_solicitada ON mensajes_pendientes (hora_solicitada)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS categorias (
			id %s,
			nombre TEXT NOT NULL,
			descripcion TEXT NOT NULL DEFAULT '',
			activo INTEGER NOT NULL DEFAULT 1,
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL
		)`, pk),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS productos (
			id %s,
			nombre TEXT NOT NULL,
			descripcion TEXT NOT NULL DEFAULT '',
			precio %s NOT NULL DEFAULT 0,
			stock INTEGER NOT NULL DEFAULT 0,
			categoria_id BIGINT NOT NULL REFERENCES categorias(id),
			activo INTEGER NOT NULL DEFAULT 1,
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL
		)`, pk, money),

		`CREATE INDEX IF NOT EXISTS idx_productos_categoria ON productos (categoria_id)`,
		`CREATE INDEX IF NOT EXISTS idx_productos_activo ON productos (activo)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS imagenes (
			id %s,
			tipo TEXT NOT NULL,
			entidad_id BIGINT NOT NULL,
			file_name TEXT NOT NULL,
			orden INTEGER NOT NULL DEFAULT 0,
			creado_en TEXT NOT NULL
		)`, pk),

		`CREATE INDEX IF NOT EXISTS idx_imagenes_entidad ON imagenes (tipo, entidad_id)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS archivos (
			id %s,
			file_name TEXT NOT NULL UNIQUE,
			nombre TEXT NOT NULL DEFAULT '',
			tipo TEXT NOT NULL DEFAULT '',
			tamano BIGINT NOT NULL DEFAULT 0,
			visibilidad TEXT NOT NULL DEFAULT 'propietario',
			user_id BIGINT NOT NULL DEFAULT 0,
			creado_en TEXT NOT NULL
		)`, pk),

		`CREATE INDEX IF NOT EXISTS idx_archivos_user ON archivos (user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_archivos_visibilidad_user ON archivos (visibilidad, user_id)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS instalaciones (
			id %s,
			tipo TEXT NOT NULL,
			nombre TEXT NOT NULL,
			estado TEXT NOT NULL,
			lat %s NOT NULL DEFAULT 0,
			lng %s NOT NULL DEFAULT 0,
			direccion TEXT NOT NULL DEFAULT '',
			zona TEXT NOT NULL DEFAULT '',
			fecha_instalacion TEXT NOT NULL DEFAULT '',
			serial TEXT NOT NULL DEFAULT '',
			descripcion TEXT,
			fabricante TEXT,
			modelo TEXT,
			instalador TEXT,
			proveedor TEXT,
			ultima_conexion TEXT,
			firmware TEXT,
			ip TEXT,
			mac TEXT,
			resolucion TEXT,
			contenido TEXT,
			senal %s,
			bateria %s,
			potencia %s,
			contacto TEXT,
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL
		)`, pk, flt, flt, flt, flt, flt),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS ventas (
			id %s,
			serie TEXT NOT NULL DEFAULT '',
			correlativo BIGINT NOT NULL DEFAULT 0,
			codigo TEXT UNIQUE,
			cliente_nombre TEXT NOT NULL DEFAULT '',
			cliente_documento TEXT NOT NULL DEFAULT '',
			cliente_direccion TEXT NOT NULL DEFAULT '',
			fecha TEXT NOT NULL,
			moneda TEXT NOT NULL DEFAULT 'PEN',
			subtotal %s NOT NULL DEFAULT 0,
			descuento %s NOT NULL DEFAULT 0,
			impuesto %s NOT NULL DEFAULT 0,
			total %s NOT NULL DEFAULT 0,
			estado TEXT NOT NULL DEFAULT 'borrador',
			observaciones TEXT NOT NULL DEFAULT '',
			user_id BIGINT NOT NULL DEFAULT 0,
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL
		)`, pk, money, money, money, money),

		`CREATE INDEX IF NOT EXISTS idx_ventas_fecha ON ventas (fecha)`,
		`CREATE INDEX IF NOT EXISTS idx_ventas_estado ON ventas (estado)`,
		`CREATE INDEX IF NOT EXISTS idx_ventas_serie ON ventas (serie)`,
		`CREATE INDEX IF NOT EXISTS idx_ventas_user ON ventas (user_id)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS venta_items (
			id %s,
			venta_id BIGINT NOT NULL REFERENCES ventas(id) ON DELETE CASCADE,
			producto_id BIGINT,
			descripcion TEXT NOT NULL DEFAULT '',
			cantidad %s NOT NULL DEFAULT 0,
			precio_unitario %s NOT NULL DEFAULT 0,
			descuento %s NOT NULL DEFAULT 0,
			impuesto_porcentaje %s NOT NULL DEFAULT 0,
			subtotal %s NOT NULL DEFAULT 0,
			impuesto %s NOT NULL DEFAULT 0,
			total %s NOT NULL DEFAULT 0
		)`, pk, flt, money, money, flt, money, money, money),

		`CREATE INDEX IF NOT EXISTS idx_venta_items_venta ON venta_items (venta_id)`,

		`CREATE TABLE IF NOT EXISTS venta_secuencias (
			serie TEXT NOT NULL,
			anio INTEGER NOT NULL,
			ultimo BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (serie, anio)
		)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS documentos (
			id %s,
			tipo TEXT NOT NULL,
			serie TEXT NOT NULL,
			anio INTEGER NOT NULL,
			correlativo BIGINT NOT NULL,
			codigo TEXT NOT NULL UNIQUE,
			politica TEXT NOT NULL DEFAULT 'inmutable',
			estado TEXT NOT NULL DEFAULT 'emitido',
			plantilla TEXT NOT NULL,
			plantilla_version TEXT NOT NULL,
			parametros_hash TEXT NOT NULL,
			parametros_json TEXT NOT NULL,
			snapshot_json TEXT NOT NULL DEFAULT '',
			version INTEGER NOT NULL DEFAULT 1,
			user_id BIGINT NOT NULL DEFAULT 0,
			creado_en TEXT NOT NULL,
			actualizado_en TEXT NOT NULL,
			emitido_en TEXT NOT NULL,
			anulado_en TEXT,
			motivo_anulacion TEXT NOT NULL DEFAULT '',
			origen_id BIGINT,
			UNIQUE (tipo, parametros_hash)
		)`, pk),

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS documento_archivos (
			id %s,
			documento_id BIGINT NOT NULL REFERENCES documentos(id) ON DELETE CASCADE,
			formato TEXT NOT NULL,
			file_name TEXT NOT NULL,
			mime TEXT NOT NULL,
			tamano BIGINT NOT NULL DEFAULT 0,
			version INTEGER NOT NULL DEFAULT 1,
			creado_en TEXT NOT NULL,
			UNIQUE (documento_id, formato, version)
		)`, pk),

		`CREATE INDEX IF NOT EXISTS idx_documento_archivos_doc ON documento_archivos (documento_id)`,
		`CREATE INDEX IF NOT EXISTS idx_documentos_tipo_estado ON documentos (tipo, estado)`,
		`CREATE INDEX IF NOT EXISTS idx_documentos_serie ON documentos (serie)`,
		`CREATE INDEX IF NOT EXISTS idx_documentos_creado ON documentos (creado_en)`,

		`CREATE TABLE IF NOT EXISTS documento_secuencias (
			tipo TEXT NOT NULL,
			serie TEXT NOT NULL,
			anio INTEGER NOT NULL,
			ultimo BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (tipo, serie, anio)
		)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS documento_eventos (
			id %s,
			documento_id BIGINT NOT NULL REFERENCES documentos(id) ON DELETE CASCADE,
			accion TEXT NOT NULL,
			detalle TEXT NOT NULL DEFAULT '',
			user_id BIGINT NOT NULL DEFAULT 0,
			creado_en TEXT NOT NULL
		)`, pk),

		`CREATE INDEX IF NOT EXISTS idx_documento_eventos_doc ON documento_eventos (documento_id)`,

		// Claves de negocio únicas. Se mantienen también en la migración 2 para
		// bases que ya existían antes de versionar el esquema.
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_buses_placa ON buses (LOWER(placa))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_username ON users (LOWER(username))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_email ON users (LOWER(email))`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_categorias_nombre ON categorias (LOWER(nombre))`,
	}
	stmts = append(stmts, requestLogStatements(d)...)
	return stmts
}
