package store

import (
	"context"

	"back/domain"
)

type CategoriaStore interface {
	Count(ctx context.Context, filters domain.CategoriaFilters) (int64, error)
	List(ctx context.Context, offset, limit int, filters domain.CategoriaFilters) ([]domain.Categoria, bool, error)
	FindByID(ctx context.Context, id int64) (*domain.Categoria, error)
	Create(ctx context.Context, c domain.Categoria) (domain.Categoria, error)
	Update(ctx context.Context, id int64, c domain.Categoria) error
	// DeleteCascade borra la categoría, sus imágenes y, si cascade es true, sus
	// productos e imágenes. Devuelve los nombres de archivo a eliminar del disco.
	DeleteCascade(ctx context.Context, id int64, cascade bool) ([]string, error)
}
