package kernel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) Claim(ctx context.Context, id domain.StepID) (domain.Claim, error) {
	inputScope, readyInput, err := s.prepareClaimInput(ctx, id)
	if err != nil {
		return domain.Claim{}, err
	}
	recoveryLimit, err := s.recoveryWorkLimit(ctx, inputScope)
	if err != nil {
		return domain.Claim{}, err
	}
	aid, err := newID()
	if err != nil {
		return domain.Claim{}, err
	}
	eid, err := newID()
	if err != nil {
		return domain.Claim{}, err
	}
	token, err := newID()
	if err != nil {
		return domain.Claim{}, err
	}
	var result domain.Claim
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		currentScope, err := claimInputScope(ctx, tx, id)
		if err != nil {
			return err
		}
		if !inputScope.SameAuthority(currentScope) {
			return domain.ErrConflict
		}
		step, err := tx.ReadStep(ctx, id)
		if err != nil {
			return err
		}
		run, err := s.claimRun(ctx, tx, step.RunID)
		if err != nil {
			return err
		}
		if step.Status != domain.StepReady || run.Status != domain.RunActive || run.CancelRequested || run.PlanRevision != step.PlanRevision {
			return domain.ErrConflict
		}
		if step.Spec.Kind == domain.StepGate {
			return domain.ErrUnsupported
		} // Gate allocation is a verification action, never a worker.
		record, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
		if err != nil {
			return err
		}
		if err := s.checkWorkCapacity(ctx, tx, run, record.Plan, recoveryLimit); err != nil {
			return err
		}
		generation, err := reserveExecution(ctx, tx, run, step)
		if err != nil {
			return err
		}
		timed, err := reserveModelTime(ctx, tx, run.ID, false, readyInput)
		if err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(token))
		a := domain.Attempt{ID: domain.AttemptID(aid), RunID: run.ID, StepID: id, PlanRevision: run.PlanRevision, WorkspaceID: step.Spec.WorkspaceID, Generation: generation, Status: domain.AttemptAllocated, Role: step.Spec.Role, Purpose: step.NextPurpose, TokenHash: hex.EncodeToString(sum[:]), Deadline: s.now().UTC().UnixMilli() + readyInput.TimeoutMillis, InputRef: readyInput.Manifest.ID, Mutable: step.Spec.Mutable}
		if timed {
			a.ModelTimeReservationMillis = readyInput.TimeoutMillis
		}
		if generation != inputScope.Generation {
			return domain.ErrConflict
		}
		if err := tx.PutArtifact(ctx, readyInput.Manifest); err != nil {
			return err
		}
		if err := tx.InsertAttempt(ctx, a); err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: domain.EffectID(eid), RunID: run.ID, AttemptID: a.ID, Kind: "start_attempt", Key: "start:" + aid, State: "pending", Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		step, err = claimedStep(step, a.ID)
		if err != nil {
			return err
		}
		if err := tx.CASStep(ctx, step, step.Version); err != nil {
			return err
		}
		step.Version++
		if err := tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "attempt.allocated", EntityID: aid, Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		result = domain.Claim{Attempt: a, Token: token, Step: step, Plan: record.Plan}
		return nil
	})
	if err != nil {
		return domain.Claim{}, withBudgetDemand(err, false, readyInput)
	}
	return result, nil
}
func reserveExecution(ctx context.Context, tx ports.StateTx, r domain.Run, step domain.Step) (int64, error) {
	if step.Spec.Mutable {
		active, err := tx.HasActiveWriter(ctx)
		if err != nil {
			return 0, err
		}
		if active {
			return 0, domain.ErrConflict
		}
	}
	if err := reserveCalls(ctx, tx, r.ID, 1, false); err != nil {
		return 0, err
	}
	if step.Spec.WorkspaceID == "" {
		return 0, nil
	}
	w, err := tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
	if err != nil {
		return 0, err
	}
	if w.Mode == "run_worktree" && w.CreatedForRunID != r.ID {
		return 0, domain.ErrUnauthorized
	}
	if w.ProjectID != r.Request.ProjectID || w.RepoID != r.Request.RepoID || (step.Spec.Mutable && w.Mode != "run_worktree") {
		return 0, domain.ErrUnauthorized
	}
	if w.OwnerRunID == r.ID && w.Reservation == "held" && w.Lifecycle == "active" {
		return w.Generation, nil
	}
	if err := tx.ReserveWorkspace(ctx, w.ID, r.ID, w.Generation); err != nil {
		return 0, err
	}
	return w.Generation + 1, nil
}

func claimedStep(step domain.Step, id domain.AttemptID) (domain.Step, error) {
	if err := domain.CheckStepTransition(step.Spec.Kind, step.Status, domain.StepRunning, domain.TransitionFacts{ExecutionAuthorized: true}); err != nil {
		return step, err
	}
	if step.NextPurpose == "submission_finalize" {
		if step.FinalizationsAllocated >= 1 {
			return step, domain.ErrConflict
		}
		step.FinalizationsAllocated++
	}
	step.Status = domain.StepRunning
	step.CurrentAttemptID = id
	return step, nil
}

func (s *Service) checkWorkCapacity(ctx context.Context, tx ports.StateTx, run domain.Run, plan domain.Plan, recoveryLimit int) error {
	if err := checkRecoveryCapacity(ctx, tx, run, plan, recoveryLimit); err != nil {
		return err
	}
	return s.checkReplayCapacity(ctx, tx, run)
}

func (s *Service) claimRun(ctx context.Context, tx ports.StateTx, id domain.RunID) (domain.Run, error) {
	r, err := tx.ReadRun(ctx, id)
	if err != nil {
		return r, err
	}
	return r, s.chatAllowed(ctx, tx, r.Request.ProjectID, r.Request.Chat)
}
