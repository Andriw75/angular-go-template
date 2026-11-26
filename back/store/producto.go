package store

import (
	"context"

	"back/domain"
)

type ProductoStore interface {
	Count(ctx context.Context, filters domain.ProductoFilters) int64
	List(ctx context.Context, offset, limit int, filters domain.ProductoFilters) ([]domain.Producto, bool)
	FindByID(ctx context.Context, id int64) (*domain.Producto, error)
	Create(ctx context.Context, p domain.Producto) (domain.Producto, error)
	Update(ctx context.Context, id int64, p domain.Producto) error
	Delete(ctx context.Context, id int64) error
	CountByCategoria(ctx context.Context, categoriaID int64) int64
	ListByCategoria(ctx context.Context, categoriaID int64) []domain.Producto
	DeleteByCategoria(ctx context.Context, categoriaID int64)
}
