package store

import (
	"context"

	"back/domain"
)

type BusStore interface {
	Count(ctx context.Context, filters domain.BusFilters) int64
	List(ctx context.Context, offset, limit int, filters domain.BusFilters) ([]domain.Bus, bool)
	FindByID(ctx context.Context, id int64) (*domain.Bus, error)
	Create(ctx context.Context, b domain.Bus) (domain.Bus, error)
	Update(ctx context.Context, id int64, b domain.Bus) error
	Delete(ctx context.Context, id int64) error
}
