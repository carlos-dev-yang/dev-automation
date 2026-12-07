package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type StateStore interface {
	Transact(context.Context, func(StateTx) error) error
	ReadRun(context.Context, domain.RunID) (domain.Run, error)
	Events(context.Context, domain.RunID, int64) ([]domain.Event, error)
}
type StateTx interface {
	FindIntake(context.Context, string, string) (domain.Run, error)
	ReadRun(context.Context, domain.RunID) (domain.Run, error)
	InsertRun(context.Context, domain.Run) error
	CASRun(context.Context, domain.Run, int64) error
	AppendEvent(context.Context, domain.Event) error
}
