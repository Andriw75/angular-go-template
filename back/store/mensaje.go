package store

import (
	"context"
	"time"

	"back/domain"
	"back/domain/inputs"
)

type MensajeStore interface {
	Create(ctx context.Context, input inputs.MensajeInput, now time.Time) (domain.MensajePendiente, error)
	Update(ctx context.Context, id int64, input inputs.MensajeUpdateInput, now time.Time, username string) (domain.MensajePendiente, error)
	Delete(ctx context.Context, id int64) error
	FindByID(ctx context.Context, id int64) (*domain.MensajePendiente, error)
	ListPasadas(ctx context.Context, offset, limit int) ([]domain.MensajePendiente, bool, error)
	CountPasadas(ctx context.Context) (int, error)
	FindAll(ctx context.Context) ([]domain.MensajePendiente, error)
}
