package channels

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"time"
)

type ReplyDriver struct {
	authority ports.ChannelReplyAuthority
	sender    ports.ChannelReplySender
}

func NewReplyDriver(authority ports.ChannelReplyAuthority, sender ports.ChannelReplySender) (*ReplyDriver, error) {
	if authority == nil || sender == nil {
		return nil, domain.ErrInvalidRequest
	}
	return &ReplyDriver{authority: authority, sender: sender}, nil
}
func (d *ReplyDriver) DispatchReply(ctx context.Context, actor, id string, version int64) (domain.ChannelReply, error) {
	current, err := d.authority.ReadChannelReply(ctx, actor, id)
	if err != nil {
		return domain.ChannelReply{}, err
	}
	if current.Status != "pending" || current.Version != version {
		return domain.ChannelReply{}, domain.ErrConflict
	}
	if err := d.sender.CheckReply(current); err != nil {
		return domain.ChannelReply{}, err
	}
	claim, err := d.authority.BeginChannelReply(ctx, actor, id, version)
	if err != nil {
		return domain.ChannelReply{}, err
	}
	work, cancel := context.WithTimeout(ctx, 10*time.Second)
	observation, sendErr := d.sender.SendReply(work, claim)
	cancel()
	if sendErr != nil || !observation.Valid() || observation.ClaimID != claim.ClaimID {
		observation = domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "unknown", FailureCode: "invalid_response"}
	}
	// A lost receipt never authorizes a second send. Detached recording is still
	// bounded by the daemon lifetime, exactly as for Run deliveries.
	record, end := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer end()
	return d.authority.RecordChannelReply(record, actor, id, observation)
}
