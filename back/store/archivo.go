package store

import (
	"context"

	"back/domain"
)

type ArchivoStore interface {
	Create(ctx context.Context, fileName, nombre, tipo string, tamano int64, visibilidad domain.Visibilidad, userID int64) (domain.Archivo, error)
	FindByID(ctx context.Context, id int64) (*domain.Archivo, error)
	FindByFileName(ctx context.Context, fileName string) (*domain.Archivo, error)
	List(ctx context.Context, offset, limit int, q string) ([]domain.Archivo, bool, error)
	ListForUser(ctx context.Context, offset, limit int, q string, userID int64) ([]domain.Archivo, bool, error)
	Count(ctx context.Context, q string) (int, error)
	CountForUser(ctx context.Context, q string, userID int64) (int, error)
	UpdateVisibilidad(ctx context.Context, id int64, vis domain.Visibilidad) error
	Delete(ctx context.Context, id int64) error
}
