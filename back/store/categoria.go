package store

import (
	"context"

	"back/domain"
)

type CategoriaStore interface {
	Count(ctx context.Context, filters domain.CategoriaFilters) int64
	List(ctx context.Context, offset, limit int, filters domain.CategoriaFilters) ([]domain.Categoria, bool)
	FindByID(ctx context.Context, id int64) (*domain.Categoria, error)
	Create(ctx context.Context, c domain.Categoria) (domain.Categoria, error)
	Update(ctx context.Context, id int64, c domain.Categoria) error
	Delete(ctx context.Context, id int64) error
}
