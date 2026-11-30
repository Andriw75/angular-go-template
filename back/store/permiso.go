package store

import (
	"context"

	"back/domain"
)

type PermisoStore interface {
	FindAll(ctx context.Context) ([]domain.Permission, error)
	FindByID(ctx context.Context, id int64) (*domain.Permission, error)
}
