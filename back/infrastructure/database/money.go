package database

import "math"

// moneyCents convierte el valor decimal que expone la API a céntimos para
// columnas BIGINT. moneyFloat hace el camino inverso al leer.
func moneyCents(value float64) int64 { return int64(math.Round(value * 100)) }

func moneyFloat(cents int64) float64 { return float64(cents) / 100 }
