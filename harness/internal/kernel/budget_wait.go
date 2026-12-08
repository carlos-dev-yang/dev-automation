package kernel

import (
	"context"
	"errors"
	"math"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type allocationBudgetError struct{ demand domain.BudgetDemand }

func (e *allocationBudgetError) Error() string { return domain.ErrBudgetExhausted.Error() }
func (e *allocationBudgetError) Unwrap() error { return domain.ErrBudgetExhausted }

func withBudgetDemand(err error, gate bool, inputs ...domain.ReadyInput) error {
	if !errors.Is(err, domain.ErrBudgetExhausted) {
		return err
	}
	demand := domain.BudgetDemand{Calls: int64(len(inputs)), Gate: gate}
	for _, input := range inputs {
		if input.TimeoutMillis <= 0 || demand.ModelTimeMillis > math.MaxInt64-input.TimeoutMillis {
			return domain.ErrInvalidRequest
		}
		demand.ModelTimeMillis += input.TimeoutMillis
	}
	return &allocationBudgetError{demand: demand}
}
func (s *Service) recordBudgetWait(ctx context.Context, tx ports.StateTx, run domain.Run, step domain.Step, failure error) error {
	var shortage *allocationBudgetError
	if !errors.As(failure, &shortage) {
		return tx.DeleteBudgetWait(ctx, run.ID)
	}
	wait := domain.BudgetWait{RunID: run.ID, PlanRevision: run.PlanRevision, PausedVersion: run.Version + 1, StepID: step.ID, StepVersion: step.Version, Demand: shortage.demand}
	if err := tx.PutBudgetWait(ctx, wait); err != nil {
		return err
	}
	raw, err := domain.EncodeStrict(wait)
	if err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "budget.waiting", EntityID: string(step.ID), Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()})
}
func quiescentRun(ctx context.Context, tx ports.StateTx, id domain.RunID) error {
	attempts, err := tx.Attempts(ctx, id)
	if err != nil {
		return err
	}
	for _, a := range attempts {
		if (a.Status != domain.AttemptExited && a.Status != domain.AttemptFailed && a.Status != domain.AttemptCancelled) || !a.CleanupComplete {
			return domain.ErrConflict
		}
	}
	unsafe, err := tx.HasUnsafeEffects(ctx, id)
	if err != nil {
		return err
	}
	if unsafe {
		return domain.ErrConflict
	}
	return nil
}
func canFundDemand(ctx context.Context, tx ports.StateTx, id domain.RunID, d domain.BudgetDemand) error {
	if d.Calls <= 0 || d.ModelTimeMillis <= 0 {
		return domain.ErrConflict
	}
	accounts, err := fundingAccounts(ctx, tx, id, d.Gate, true)
	if err != nil {
		return err
	}
	for _, account := range accounts {
		calls, err := tx.ReadBudget(ctx, account.id)
		if err != nil {
			return err
		}
		if err := calls.Reserve(d.Calls, account.gate); err != nil {
			return err
		}
		timed, err := tx.ReadModelTimeBudget(ctx, account.id)
		if err != nil {
			return err
		}
		if timed.Limit == 0 {
			continue
		}
		if err := timed.Reserve(d.ModelTimeMillis, account.gate); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) ResumeBudgetRun(ctx context.Context, id domain.RunID, actor string, version int64) (domain.Run, error) {
	var result domain.Run
	if version <= 0 {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		if run.Version != version || run.Status != domain.RunWaiting || run.WaitReason != "budget" || run.CancelRequested {
			return domain.ErrConflict
		}
		wait, err := tx.ReadBudgetWait(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrConflict
		}
		if err != nil {
			return err
		}
		if wait.PlanRevision != run.PlanRevision || wait.PausedVersion > run.Version {
			return domain.ErrConflict
		}
		step, err := tx.ReadStep(ctx, wait.StepID)
		if err != nil {
			return err
		}
		if step.RunID != id || step.PlanRevision != run.PlanRevision || step.Version != wait.StepVersion || (step.Status != domain.StepReady && step.Status != domain.StepVerifying) {
			return domain.ErrConflict
		}
		if err := quiescentRun(ctx, tx, id); err != nil {
			return err
		}
		if err := canFundDemand(ctx, tx, id, wait.Demand); err != nil {
			return err
		}
		if err := restoreBudgetWorkspace(ctx, tx, run, step); err != nil {
			return err
		}
		facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}
		if err := domain.CheckRunTransition(run.Status, domain.RunActive, facts); err != nil {
			return err
		}
		run.Status = domain.RunActive
		run.WaitReason = ""
		if err := tx.CASRun(ctx, run, version); err != nil {
			return err
		}
		if err := tx.DeleteBudgetWait(ctx, id); err != nil {
			return err
		}
		if err := tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "budget.resumed", EntityID: string(step.ID), Payload: actor, CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		run.Version++
		result = run
		return nil
	})
	return result, err
}
