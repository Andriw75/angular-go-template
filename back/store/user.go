package store

import (
	"context"

	"back/domain"
	"back/domain/inputs"
)

type UserStore interface {
	Create(ctx context.Context, input inputs.UserInput) (domain.User, error)
	Update(ctx context.Context, id int64, input inputs.UserUpdateInput) error
	UpdatePassword(ctx context.Context, id int64, hash string, mustChange bool) error
	Delete(ctx context.Context, id int64) error
	FindByUsername(ctx context.Context, username string) (*domain.User, error)
	FindByID(ctx context.Context, id int64) (*domain.User, error)
	FindAll(ctx context.Context) ([]domain.User, error)
}
