package store

import (
	"context"

	"back/domain"
)

type SlowQueryNotifier interface {
	Notify(event string, info domain.SlowQueryInfo)
}

type SlowQueryStore interface {
	Start(ctx context.Context, ownerID int64, input domain.SlowQueryInput) (domain.SlowQueryInfo, error)
	RunSync(ctx context.Context, ownerID int64, input domain.SlowQueryInput) (domain.SlowQueryInfo, error)
	List() []domain.SlowQueryInfo
	Cancel(ctx context.Context, id string) (domain.SlowQueryInfo, error)
	CancelAll(ctx context.Context)
}
