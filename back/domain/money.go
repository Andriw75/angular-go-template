package domain

import (
	"encoding/json"
	"math"
)

// Money representa un importe en céntimos. Evita acumular errores de coma
// flotante en ventas, impuestos y descuentos.
type Money int64

const moneyScale = 100

func MoneyFromFloat(value float64) Money {
	return Money(math.Round(value * moneyScale))
}

func (m Money) Float64() float64 {
	return float64(m) / moneyScale
}

func (m Money) Cents() int64 { return int64(m) }

func (m Money) Add(other Money) Money { return m + other }

func (m Money) Sub(other Money) Money { return m - other }

func (m Money) MulFloat(factor float64) Money {
	return Money(math.Round(float64(m) * factor))
}

func (m Money) IsNegative() bool { return m < 0 }

// MarshalJSON mantiene el contrato numérico que ya consume el frontend.
func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.Float64())
}

func (m *Money) UnmarshalJSON(data []byte) error {
	var value float64
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*m = MoneyFromFloat(value)
	return nil
}
