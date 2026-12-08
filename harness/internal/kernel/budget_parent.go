package kernel

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func admitBudgetParent(ctx context.Context, tx ports.StateTx, child domain.Run) error {
	link := child.Request.BudgetParent
	if link == nil {
		return nil
	}
	parent, err := tx.ReadRun(ctx, link.RunID)
	if err != nil {
		return err
	}
	if parent.Request.Actor != child.Request.Actor {
		return domain.ErrUnauthorized
	}
	if parent.ParentRunID != "" {
		return domain.ErrUnsupported
	}
	if parent.Version != link.ExpectedVersion || parent.CancelRequested || parent.Status == domain.RunStopping || parent.Status == domain.RunCancelled {
		return domain.ErrConflict
	}
	if _, err := tx.ReadBudget(ctx, parent.ID); err != nil {
		return err
	}
	children, err := tx.BudgetChildren(ctx, parent.ID)
	if err != nil {
		return err
	}
	if len(children) >= 1000 {
		return domain.ErrInvalidRequest
	}
	if err := tx.CASRun(ctx, parent, parent.Version); err != nil {
		return err
	}
	raw, err := domain.EncodeStrict(link)
	if err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: parent.ID, Kind: "budget.child_authorized", EntityID: string(child.ID), Payload: string(raw), CreatedAt: child.CreatedAt})
}

type fundingAccount struct {
	id   domain.RunID
	gate bool
}

// The parent's gate reserve belongs to the original workflow, not a child's
// evaluators. A terminal original workflow no longer needs that reserve.
func fundingAccounts(ctx context.Context, tx ports.StateTx, id domain.RunID, gate, admission bool) ([]fundingAccount, error) {
	accounts := []fundingAccount{{id: id, gate: gate}}
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return nil, err
	}
	if run.ParentRunID == "" {
		return accounts, nil
	}
	parent, err := tx.ReadRun(ctx, run.ParentRunID)
	if err != nil {
		return nil, err
	}
	if parent.Request.Actor != run.Request.Actor || parent.ParentRunID != "" {
		return nil, domain.ErrUnauthorized
	}
	if admission && (parent.CancelRequested || parent.Status == domain.RunStopping || parent.Status == domain.RunCancelled) {
		return nil, domain.ErrConflict
	}
	return append(accounts, fundingAccount{id: parent.ID, gate: parent.Status.Terminal()}), nil
}

func reserveCalls(ctx context.Context, tx ports.StateTx, id domain.RunID, amount int64, gate bool) error {
	accounts, err := fundingAccounts(ctx, tx, id, gate, true)
	if err != nil {
		return err
	}
	for _, account := range accounts {
		b, err := tx.ReadBudget(ctx, account.id)
		if err != nil {
			return err
		}
		if err := b.Reserve(amount, account.gate); err != nil {
			return err
		}
		if err := tx.WriteBudget(ctx, account.id, b); err != nil {
			return err
		}
	}
	return nil
}

func settleCalls(ctx context.Context, tx ports.StateTx, a domain.Attempt) error {
	actual := domain.KnownInt64{}
	switch a.StartOutcome {
	case "started":
		actual = domain.KnownInt64{Known: true, Value: 1}
	case "not_started":
		actual = domain.KnownInt64{Known: true}
	}
	accounts, err := fundingAccounts(ctx, tx, a.RunID, false, false)
	if err != nil {
		return err
	}
	for _, account := range accounts {
		b, err := tx.ReadBudget(ctx, account.id)
		if err != nil {
			return err
		}
		if err := b.Settle(1, actual); err != nil {
			return err
		}
		if err := tx.WriteBudget(ctx, account.id, b); err != nil {
			return err
		}
	}
	return nil
}
