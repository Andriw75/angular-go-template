package store

import (
	"context"

	"back/domain"
)

type InstalacionStore interface {
	List(ctx context.Context) ([]domain.Instalacion, error)
	FindByID(ctx context.Context, id int64) (*domain.Instalacion, error)
	Create(ctx context.Context, i domain.Instalacion) (domain.Instalacion, error)
	Update(ctx context.Context, id int64, i domain.Instalacion) error
	Delete(ctx context.Context, id int64) error
}
