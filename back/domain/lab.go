package domain

import (
	"errors"
	"time"
)

var (
	ErrSlowQueryNotFound    = errors.New("consulta no encontrada")
	ErrSlowQueryUnsupported = errors.New("el laboratorio solo esta disponible en postgres")
	ErrSlowQueryLimit       = errors.New("limite de consultas concurrentes alcanzado")
	ErrSlowQueryInvalid     = errors.New("parametros de consulta invalidos")
)

type SlowQueryModo string

const (
	SlowQuerySleep SlowQueryModo = "sleep"
	SlowQueryCPU   SlowQueryModo = "cpu"
)

type SlowQueryEstado string

const (
	SlowQueryEjecutando SlowQueryEstado = "ejecutando"
	SlowQueryCancelando SlowQueryEstado = "cancelando"
	SlowQueryCancelada  SlowQueryEstado = "cancelada"
	SlowQueryCompletada SlowQueryEstado = "completada"
	SlowQueryError      SlowQueryEstado = "error"
)

type SlowQueryInput struct {
	Modo     SlowQueryModo
	Segundos int
	Filas    int64
}

type SlowQueryInfo struct {
	ID               string          `json:"id"`
	OwnerID          int64           `json:"owner_id"`
	Modo             SlowQueryModo   `json:"modo"`
	PID              int             `json:"pid"`
	Estado           SlowQueryEstado `json:"estado"`
	Segundos         int             `json:"segundos"`
	FilasSolicitadas int64           `json:"filas_solicitadas"`
	FilasProcesadas  int64           `json:"filas_procesadas"`
	IniciadoEn       time.Time       `json:"iniciado_en"`
	FinalizadoEn     *time.Time      `json:"finalizado_en,omitempty"`
	Error            string          `json:"error,omitempty"`
}
