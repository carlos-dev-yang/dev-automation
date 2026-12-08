package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ChannelState interface {
	ReadChannelControl(context.Context, string) (domain.ChannelControlReceipt, error)
	InsertChannelControl(context.Context, domain.ChannelControlReceipt) error
	ReadChannelBinding(context.Context, domain.ChannelIdentity) (domain.ChannelBindingRecord, error)
	FindChannelBindingCommand(context.Context, domain.ChannelIdentity, string) (domain.ChannelBindingRecord, error)
	InsertChannelBinding(context.Context, domain.ChannelBindingRecord) error
	ReadChannelIntake(context.Context, string) (domain.ChannelIntakeReceipt, error)
	InsertChannelIntake(context.Context, domain.ChannelIntakeReceipt) error
}
