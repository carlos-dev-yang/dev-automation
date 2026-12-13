package channels

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type ReceptionDriver struct {
	authority      ports.ChannelReceptionAuthority
	receiver       ports.ChannelReceiver
	actor, account string
	wake           func()
	polling        atomic.Bool
}

type ReceptionResult struct {
	Cursor                       domain.ChannelCursor
	Received, Accepted, Rejected int
}

func NewReceptionDriver(authority ports.ChannelReceptionAuthority, receiver ports.ChannelReceiver, actor, account string, wake func()) (*ReceptionDriver, error) {
	if authority == nil || receiver == nil || !(domain.ChannelCursor{Owner: actor, AccountID: account}).Valid() {
		return nil, domain.ErrInvalidRequest
	}
	return &ReceptionDriver{authority: authority, receiver: receiver, actor: actor, account: account, wake: wake}, nil
}

// Poll processes one entire batch through existing admission and receipts. The
// local overlap guard is only for network polling, never Run execution authority.
func (d *ReceptionDriver) Poll(ctx context.Context) (ReceptionResult, error) {
	if !d.polling.CompareAndSwap(false, true) {
		return ReceptionResult{}, domain.ErrConflict
	}
	defer d.polling.Store(false)
	before, err := d.authority.ReadChannelCursor(ctx, d.actor, d.account)
	if err != nil {
		return ReceptionResult{}, err
	}
	offset := before.PollOffset(time.Now().UnixMilli())
	poll, cancel := context.WithTimeout(ctx, 35*time.Second)
	updates, err := d.receiver.Receive(poll, offset)
	cancel()
	if err != nil {
		return ReceptionResult{}, err
	}
	if !validReceptionBatch(updates, d.account, offset) {
		return ReceptionResult{}, domain.ErrInvalidRequest
	}
	result := ReceptionResult{Received: len(updates)}
	for _, update := range updates {
		receipt, err := d.receiveUpdate(ctx, update)
		if err != nil {
			return ReceptionResult{}, err
		}
		if !receipt.Valid() || receipt.Owner != d.actor || receipt.UpdateHash != update.Hash() {
			return ReceptionResult{}, domain.ErrConflict
		}
		if receipt.Disposition == "accepted" {
			result.Accepted++
		} else {
			result.Rejected++
		}
	}
	// The first receipt may create version 1; compare the actual poll offset again
	// in the kernel instead of guessing a version or acknowledging a subset.
	current, err := d.authority.ReadChannelCursor(ctx, d.actor, d.account)
	if err != nil {
		return ReceptionResult{}, err
	}
	result.Cursor, err = d.authority.AdvanceChannelCursor(ctx, d.actor, current, offset, updates)
	if err != nil {
		return ReceptionResult{}, err
	}
	return result, nil
}

func validReceptionBatch(updates []domain.ChannelUpdate, account string, offset int64) bool {
	if len(updates) > 20 {
		return false
	}
	previous := int64(-1)
	for _, update := range updates {
		if !update.Valid() || update.AccountID != account || update.Sequence < offset || update.Sequence <= previous {
			return false
		}
		previous = update.Sequence
	}
	return true
}

func (d *ReceptionDriver) receiveUpdate(ctx context.Context, update domain.ChannelUpdate) (domain.ChannelReceptionReceipt, error) {
	receipt, err := d.authority.RecordChannelReception(ctx, d.actor, update)
	if err == nil {
		return receipt, nil
	}
	if !errors.Is(err, domain.ErrNotFound) || update.Envelope == nil {
		return domain.ChannelReceptionReceipt{}, err
	}
	command, err := domain.ParseChannelCommand(update.Envelope.Text)
	if err != nil {
		return d.authority.RejectUnadmittedChannelUpdate(ctx, d.actor, update)
	}
	binding, err := d.authority.ReadChannelBinding(ctx, d.actor, update.Envelope.Identity)
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrUnauthorized) || err == nil && !binding.Command.Enabled {
		return d.authority.RejectUnadmittedChannelUpdate(ctx, d.actor, update)
	}
	if err != nil {
		return domain.ChannelReceptionReceipt{}, err
	}
	if err := d.applyCommand(ctx, update, binding, command); err != nil {
		if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrUnauthorized) {
			return d.authority.RejectUnadmittedChannelUpdate(ctx, d.actor, update)
		}
		return domain.ChannelReceptionReceipt{}, err
	}
	if d.wake != nil {
		d.wake()
	}
	return d.authority.RecordChannelReception(ctx, d.actor, update)
}

func (d *ReceptionDriver) applyCommand(ctx context.Context, update domain.ChannelUpdate, binding domain.ChannelBindingRecord, command domain.ChannelCommand) error {
	if command.Action == "ask" || command.Action == "work" {
		goal := domain.GoalAnswer
		if command.Action == "work" {
			goal = domain.GoalValidated
		}
		_, err := d.authority.SubmitChannelGoal(ctx, d.actor, domain.ChannelGoalRequest{Envelope: *update.Envelope, ExpectedBindingRevision: binding.Revision, Goal: goal, Routing: command.Routing})
		return err
	}
	_, err := d.authority.ApplyChannelControl(ctx, d.actor, domain.ChannelControlRequest{ScopeConfirmed: command.ScopeConfirmed, Envelope: *update.Envelope, ExpectedBindingRevision: binding.Revision, Action: command.Action, RunID: command.RunID, ExpectedRunVersion: command.RunVersion, DecisionID: command.DecisionID, Answer: command.Answer})
	return err
}
