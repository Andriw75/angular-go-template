package store

import (
	"context"

	"back/domain"
	"back/domain/inputs"
)

type VentaStore interface {
	List(ctx context.Context, offset, limit int, filters domain.VentaFilters) ([]domain.Venta, bool, error)
	Count(ctx context.Context, filters domain.VentaFilters) (int, error)
	FindByID(ctx context.Context, id int64) (*domain.Venta, error)
	Create(ctx context.Context, input inputs.VentaInput, userID int64) (domain.Venta, error)
	Update(ctx context.Context, id int64, input inputs.VentaInput) (domain.Venta, error)
	Delete(ctx context.Context, id int64) error
	Emit(ctx context.Context, id int64) (domain.Venta, error)
	Annul(ctx context.Context, id int64, motivo string, userID int64) (domain.Venta, error)
}
