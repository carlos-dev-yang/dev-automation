// Package channels connects channel side effects to existing kernel authority.
// It owns no Run state, workflow, database, or execution queue.
package channels

import (
	"context"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type DeliveryDriver struct {
	authority ports.ChannelDeliveryAuthority
	sender    ports.ChannelSender
}

func NewDeliveryDriver(authority ports.ChannelDeliveryAuthority, sender ports.ChannelSender) (*DeliveryDriver, error) {
	if authority == nil || sender == nil {
		return nil, domain.ErrInvalidRequest
	}
	return &DeliveryDriver{authority: authority, sender: sender}, nil
}

func (d *DeliveryDriver) Dispatch(ctx context.Context, actor, id string, version int64) (domain.ChannelDelivery, error) {
	current, err := d.authority.ReadChannelDelivery(ctx, actor, id)
	if err != nil {
		return domain.ChannelDelivery{}, err
	}
	if current.Status != "pending" || current.Version != version {
		return domain.ChannelDelivery{}, domain.ErrConflict
	}
	if err := d.sender.CheckDelivery(current); err != nil {
		return domain.ChannelDelivery{}, err
	}
	claim, err := d.authority.BeginChannelDelivery(ctx, actor, id, version)
	if err != nil {
		return domain.ChannelDelivery{}, err
	}
	work, cancel := context.WithTimeout(ctx, 10*time.Second)
	observation, sendErr := d.sender.Send(work, claim)
	cancel()
	if sendErr != nil || !observation.Valid() || observation.ClaimID != claim.ClaimID {
		observation = domain.ChannelDeliveryObservation{ClaimID: claim.ClaimID, Outcome: "unknown", FailureCode: "invalid_response"}
	}
	// Request cancellation cannot erase an issued write. Recording remains finite
	// and obeys the daemon lifetime; failure leaves the original claim unreissued.
	record, end := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer end()
	return d.authority.RecordChannelDelivery(record, actor, id, observation)
}
