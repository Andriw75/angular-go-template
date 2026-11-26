package store

import (
	"context"

	"back/domain"
)

type ImagenStore interface {
	Add(ctx context.Context, tipo string, entidadID int64, fileName string) (domain.Imagen, error)
	ListAll(ctx context.Context) []domain.Imagen
	ListByEntidad(ctx context.Context, tipo string, entidadID int64) []domain.Imagen
	Reorder(ctx context.Context, tipo string, entidadID int64, ids []int64) error
	FindByID(ctx context.Context, id int64) (*domain.Imagen, error)
	FindByFileName(ctx context.Context, fileName string) (*domain.Imagen, error)
	Delete(ctx context.Context, id int64) error
	DeleteByEntidad(ctx context.Context, tipo string, entidadID int64) []string
}
