package store

import (
	"context"

	"back/domain"
	"back/domain/inputs"
)

type DocumentoStore interface {
	FindByHash(ctx context.Context, tipo, hash string) (*domain.Documento, error)
	FindByID(ctx context.Context, id int64) (*domain.Documento, error)
	List(ctx context.Context, offset, limit int, filters domain.DocumentoFilters) ([]domain.Documento, bool, error)
	Count(ctx context.Context, filters domain.DocumentoFilters) (int, error)
	CreateWithCorrelativo(ctx context.Context, input inputs.DocumentoCreateInput, build func(codigo string) ([]domain.DocumentoArchivo, error)) (domain.Documento, error)
	AddVersion(ctx context.Context, id int64, snapshotJSON string, build func(codigo string, version int) ([]domain.DocumentoArchivo, error)) (domain.Documento, error)
	Annul(ctx context.Context, id int64, motivo string, userID int64) (domain.Documento, error)
}
