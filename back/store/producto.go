package store

import (
	"context"

	"back/domain"
)

type ProductoStore interface {
	Count(ctx context.Context, filters domain.ProductoFilters) (int64, error)
	List(ctx context.Context, offset, limit int, filters domain.ProductoFilters) ([]domain.Producto, bool, error)
	FindByID(ctx context.Context, id int64) (*domain.Producto, error)
	Create(ctx context.Context, p domain.Producto) (domain.Producto, error)
	Update(ctx context.Context, id int64, p domain.Producto) error
	// DeleteCascade borra el producto y sus imágenes en una sola transacción.
	// Devuelve los nombres de archivo a eliminar del disco.
	DeleteCascade(ctx context.Context, id int64) ([]string, error)
	CountByCategoria(ctx context.Context, categoriaID int64) (int64, error)
	ListByCategoria(ctx context.Context, categoriaID int64) ([]domain.Producto, error)
	DeleteByCategoria(ctx context.Context, categoriaID int64) error
}
