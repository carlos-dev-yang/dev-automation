package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ChannelState interface {
	SentChatSource(context.Context, domain.ChannelBindingRecord, string) (string, error)
	PendingChannelReplyIDs(context.Context, string, string) ([]string, error)
	ReadChannelReply(context.Context, string) (domain.ChannelReply, error)
	InsertChannelReply(context.Context, domain.ChannelReply) error
	CASChannelReply(context.Context, domain.ChannelReply, int64) error
	ChannelReplyHistory(context.Context, string) ([]domain.ChannelReply, error)
	CurrentChannelDecision(context.Context, domain.RunID, int64) (domain.Decision, error)
	PendingChannelNotificationIDs(context.Context, string, string) ([]string, error)
	EventMetadataPage(context.Context, int64) ([]domain.EventNotice, error)
	ReadChannelNotificationCursor(context.Context, string) (domain.ChannelNotificationCursor, error)
	CASChannelNotificationCursor(context.Context, domain.ChannelNotificationCursor, int64) error
	ReadChannelNotificationHead(context.Context, domain.RunID) (domain.ChannelNotificationHead, error)
	CASChannelNotificationHead(context.Context, domain.ChannelNotificationHead, int64) error
	ChannelMessageRejected(context.Context, string) (bool, error)
	ReadChannelReception(context.Context, string, int64) (domain.ChannelReceptionReceipt, error)
	InsertChannelReception(context.Context, domain.ChannelReceptionReceipt) error
	ReadChannelCursor(context.Context, string) (domain.ChannelCursor, error)
	CASChannelCursor(context.Context, domain.ChannelCursor, int64) error
	ReadChannelOrigin(context.Context, domain.RunID) (domain.ChannelIntakeReceipt, error)
	ReadEventNotice(context.Context, domain.RunID, int64) (domain.EventNotice, error)
	ReadChannelDelivery(context.Context, string) (domain.ChannelDelivery, error)
	InsertChannelDelivery(context.Context, domain.ChannelDelivery) error
	CASChannelDelivery(context.Context, domain.ChannelDelivery, int64) error
	ChannelDeliveryHistory(context.Context, string, int64) ([]domain.ChannelDelivery, error)
	ReadChannelControl(context.Context, string) (domain.ChannelControlReceipt, error)
	InsertChannelControl(context.Context, domain.ChannelControlReceipt) error
	ReadChannelBinding(context.Context, domain.ChannelIdentity) (domain.ChannelBindingRecord, error)
	FindChannelBindingCommand(context.Context, domain.ChannelIdentity, string) (domain.ChannelBindingRecord, error)
	InsertChannelBinding(context.Context, domain.ChannelBindingRecord) error
	ReadChannelIntake(context.Context, string) (domain.ChannelIntakeReceipt, error)
	InsertChannelIntake(context.Context, domain.ChannelIntakeReceipt) error
}
