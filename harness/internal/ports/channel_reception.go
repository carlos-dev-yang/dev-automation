package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ChannelReceiver interface {
	// Receive honors cancellation, uses only the supplied offset, and returns the
	// complete bounded batch. It cannot acknowledge a later offset on its own.
	Receive(context.Context, int64) ([]domain.ChannelUpdate, error)
}

type ChannelReceptionAuthority interface {
	ReadChannelCursor(context.Context, string, string) (domain.ChannelCursor, error)
	RecordChannelReception(context.Context, string, domain.ChannelUpdate) (domain.ChannelReceptionReceipt, error)
	RejectUnadmittedChannelUpdate(context.Context, string, domain.ChannelUpdate) (domain.ChannelReceptionReceipt, error)
	AdvanceChannelCursor(context.Context, string, domain.ChannelCursor, int64, []domain.ChannelUpdate) (domain.ChannelCursor, error)
	ReadChannelBinding(context.Context, string, domain.ChannelIdentity) (domain.ChannelBindingRecord, error)
	SubmitChannelGoal(context.Context, string, domain.ChannelGoalRequest) (domain.ChannelIntakeReceipt, error)
	ApplyChannelControl(context.Context, string, domain.ChannelControlRequest) (domain.ChannelControlReceipt, error)
}
