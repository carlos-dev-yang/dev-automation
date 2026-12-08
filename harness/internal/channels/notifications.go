package channels

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"sync/atomic"
	"time"
)

var ErrNotificationSuspended = errors.New("channel_notification_suspended")

type NotificationDriver struct {
	authority      ports.ChannelNotificationAuthority
	delivery       ports.ChannelDeliveryDispatcher
	actor, account string
	active         atomic.Bool
}

type NotificationResult struct {
	Scanned             int
	DeliveryID, Outcome string
}

// NotificationFailure carries safe journal identity and provider backoff facts,
// never raw response bodies, URLs, or secret-bearing error strings.
type NotificationFailure struct {
	DeliveryID, Outcome, Code string
	RetryAfterSeconds         int64
}

func (*NotificationFailure) Error() string { return "channel_notification_failed" }

func NewNotificationDriver(authority ports.ChannelNotificationAuthority, delivery ports.ChannelDeliveryDispatcher, actor, account string) (*NotificationDriver, error) {
	if authority == nil || delivery == nil || !(domain.ChannelNotificationCursor{AccountID: account, Owner: actor}).Valid() {
		return nil, domain.ErrInvalidRequest
	}
	return &NotificationDriver{authority: authority, delivery: delivery, actor: actor, account: account}, nil
}

// Tick performs one metadata page and at most one existing journal dispatch.
// Restart recovery comes from persisted pending heads, never Prepared in memory.
func (d *NotificationDriver) Tick(ctx context.Context) (NotificationResult, error) {
	if !d.active.CompareAndSwap(false, true) {
		return NotificationResult{}, domain.ErrConflict
	}
	defer d.active.Store(false)
	projection, err := d.authority.MaterializeChannelNotifications(ctx, d.actor, d.account)
	if err != nil {
		return NotificationResult{}, err
	}
	result := NotificationResult{Scanned: projection.Scanned}
	pending, err := d.authority.CollectChannelNotifications(ctx, d.actor, d.account)
	if err != nil {
		return result, err
	}
	if len(pending) == 0 {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	current := pending[0]
	result.DeliveryID = current.ID
	delivered, err := d.delivery.Dispatch(ctx, d.actor, current.ID, current.Version)
	if err != nil {
		return result, errors.Join(err, &NotificationFailure{DeliveryID: current.ID, Code: "dispatch_failed"})
	}
	result.Outcome = delivered.Status
	if delivered.Status != "sent" {
		failure := &NotificationFailure{DeliveryID: current.ID, Outcome: delivered.Status, Code: "invalid_response"}
		if delivered.Observation != nil {
			failure.Code, failure.RetryAfterSeconds = delivered.Observation.FailureCode, delivered.Observation.RetryAfterSeconds
		}
		return result, errors.Join(ErrNotificationSuspended, failure)
	}
	return result, nil
}

// Run deliberately does not retry dispatch failures. A stored unknown/issued
// claim remains unreissued even after an explicit operator restart.
func (d *NotificationDriver) Run(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := d.Tick(ctx); err != nil {
			return errors.Join(ErrNotificationSuspended, err)
		}
		if err := waitReception(ctx, time.Second); err != nil {
			return err
		}
	}
}
