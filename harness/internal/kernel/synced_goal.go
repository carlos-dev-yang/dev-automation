package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func canApproveSync(run domain.Run) bool {
	return (remoteGoal(run.Request.Goal) && run.Status == domain.RunWaiting && run.WaitReason == "remote_integration") || (run.Request.Goal == domain.GoalValidated && run.Status == domain.RunDone) ||
		(run.Request.Goal == domain.GoalSynced && run.Status == domain.RunWaiting && (run.WaitReason == "sync_approval" || run.WaitReason == "sync_failed"))
}

// AwaitSyncApproval preserves the original goal and candidate. It does not
// grant a remote action, issue another Attempt, or start terminal cleanup.
func (s *Service) AwaitSyncApproval(ctx context.Context, id domain.RunID) (domain.Run, error) {
	run, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return run, err
	}
	accepted, err := s.ReadValidatedResult(ctx, id, run.Request.Actor)
	if err != nil {
		return domain.Run{}, err
	}
	var result domain.Run
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if current.Version != run.Version || current.Request.Goal != domain.GoalSynced || current.CancelRequested {
			return domain.ErrConflict
		}
		if current.Status == domain.RunWaiting && current.WaitReason == "sync_approval" {
			result = current
			return nil
		}
		if current.Status != domain.RunActive {
			return domain.ErrConflict
		}
		if _, _, err := readSync(ctx, tx, id); !errors.Is(err, domain.ErrNotFound) {
			if err != nil {
				return err
			}
			return domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, accepted.Candidate.StepID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(candidate, accepted.Candidate) {
			return domain.ErrConflict
		}
		if unsafe, err := tx.HasUnsafeEffects(ctx, id); err != nil {
			return err
		} else if unsafe {
			return domain.ErrConflict
		}
		facts := domain.TransitionFacts{WaitReason: "sync_approval"}
		if err := domain.CheckRunTransition(current.Status, domain.RunWaiting, facts); err != nil {
			return err
		}
		current.Status, current.WaitReason = domain.RunWaiting, "sync_approval"
		if err := tx.CASRun(ctx, current, current.Version); err != nil {
			return err
		}
		result = current
		result.Version++
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "run.sync_approval", EntityID: string(id), Payload: accepted.Candidate.Target.Commit.OID, CreatedAt: s.now().UTC().UnixMilli()})
	})
	return result, err
}

func cancelPendingSync(ctx context.Context, tx ports.StateTx, id domain.RunID, now int64) error {
	r, e, err := readSync(ctx, tx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if e.State != "pending" {
		return nil
	}
	r.Status, r.FailureCode = "cancelled", "run_cancelled"
	return saveSync(ctx, tx, e, r, now)
}

// Remote effect facts survive concurrent cancellation. Only the original sync
// wait can be resolved; another wait or a stopped Run is never revived.
func advanceSyncedGoal(ctx context.Context, tx ports.StateTx, sync domain.SyncRecord, now int64) error {
	run, err := tx.ReadRun(ctx, sync.RunID)
	if err != nil {
		return err
	}
	if run.Request.Goal != domain.GoalSynced || run.CancelRequested || run.Status != domain.RunWaiting || (run.WaitReason != "sync_approval" && run.WaitReason != "sync_failed") {
		return nil
	}
	switch sync.Status {
	case "succeeded":
		if _, err := syncedGoalProof(ctx, tx, run); err != nil {
			return err
		}
		if unsafe, err := tx.HasUnsafeEffects(ctx, run.ID); err != nil {
			return err
		} else if unsafe {
			return domain.ErrConflict
		}
		facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}
		if err := domain.CheckRunTransition(run.Status, domain.RunActive, facts); err != nil {
			return err
		}
		run.Status, run.WaitReason = domain.RunActive, ""
	case "failed", "unknown", "cancelled":
		if run.WaitReason == "sync_failed" {
			return nil
		}
		run.WaitReason = "sync_failed"
	default:
		return nil
	}
	if err := tx.CASRun(ctx, run, run.Version); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "run.sync_resolved", EntityID: string(sync.EffectID), Payload: string(run.Status) + ":" + run.WaitReason, CreatedAt: now})
}

func syncedGoalProof(ctx context.Context, tx ports.StateTx, run domain.Run) (domain.SyncRecord, error) {
	var empty domain.SyncRecord
	sync, _, err := readSync(ctx, tx, run.ID)
	if err != nil {
		return empty, err
	}
	plan, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return empty, err
	}
	steps, err := tx.ReadSteps(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return empty, err
	}
	step, err := validatedResultStep(run, plan.Plan, steps)
	if err != nil {
		return empty, err
	}
	candidate, err := tx.ReadCandidate(ctx, step.ID)
	if err != nil {
		return empty, err
	}
	batch, err := tx.ReadBatch(ctx, step.CurrentBatchID)
	if err != nil {
		return empty, err
	}
	if !validResultBinding(run, plan.Plan, step, candidate, batch) || !reflect.DeepEqual(sync.Candidate, candidate) ||
		sync.Actor != run.Request.Actor || sync.PlanRevision != run.PlanRevision || sync.Project.ID != run.Request.ProjectID ||
		sync.BatchID != batch.ID || sync.ContractHash != batch.ContractHash || sync.Status != "succeeded" ||
		!sync.Observation.Exists || sync.ObservedAt <= 0 || sync.Observation.OID != candidate.Target.Commit.OID || sync.Command.CandidateOID != candidate.Target.Commit.OID {
		return empty, domain.ErrConflict
	}
	return sync, nil
}

func (d *RunDriver) advanceSyncWait(ctx context.Context, run domain.Run, recovering bool) error {
	if d.drivers.Sync == nil {
		return domain.ErrUnsupported
	}
	if recovering {
		if err := d.drivers.Sync.Advance(ctx, run.ID, true); err != nil {
			return err
		}
	}
	if err := d.drivers.Sync.Advance(ctx, run.ID, false); err != nil {
		return err
	}
	current, err := d.service.store.ReadRun(ctx, run.ID)
	if err != nil {
		return err
	}
	if current.Status == domain.RunActive || current.Status == domain.RunStopping {
		_, err = d.service.FinishRun(ctx, run.ID)
	}
	return err
}

func (d *RunDriver) finishSyncedPlan(ctx context.Context, run domain.Run) error {
	if d.drivers.Sync == nil {
		return domain.ErrUnsupported
	}
	_, err := d.service.ReadSync(ctx, run.ID, run.Request.Actor)
	if errors.Is(err, domain.ErrNotFound) {
		_, err = d.service.AwaitSyncApproval(ctx, run.ID)
		return err
	}
	if err != nil {
		return err
	}
	_, err = d.service.FinishRun(ctx, run.ID)
	return err
}
