package kernel

import (
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func blockingSkillReview(ctx context.Context, tx ports.StateTx, run domain.Run) (*domain.EvolutionFinding, error) {
	f, err := tx.BlockingSkillFinding(ctx, run.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if f.Source.RunID != run.ID || f.Owner != run.Request.Actor || f.ProjectID != run.Request.ProjectID || f.Status != "confirmed" || f.ConfirmedCause != "skill" {
		return nil, domain.ErrConflict
	}
	return &f, nil
}

func requireSkillReviewAcknowledged(ctx context.Context, tx ports.StateTx, run domain.Run) error {
	pending, err := tx.HasPendingSkillReview(ctx, run.ID)
	if err != nil {
		return err
	}
	if pending {
		return domain.ErrSkillReviewRequired
	}
	return requireSkillReviewClear(ctx, tx, run)
}

func requireSkillReviewClear(ctx context.Context, tx ports.StateTx, run domain.Run) error {
	f, err := blockingSkillReview(ctx, tx, run)
	if err != nil {
		return err
	}
	if f != nil {
		return domain.ErrSkillReviewRequired
	}
	return nil
}

// ResumeSkillReviewRun only clears a cause-correction hold. A future publication/revision
// acceptance must explicitly resolve its own linked Finding; a budget grant,
// candidate PASS or activation alone never clears a confirmed skill defect.
func (s *Service) ResumeSkillReviewRun(ctx context.Context, id domain.RunID, actor string, version int64) (domain.Run, error) {
	var result domain.Run
	if version <= 0 {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		if run.Version != version || run.Status != domain.RunWaiting || run.WaitReason != "skill_review" || run.CancelRequested {
			return domain.ErrConflict
		}
		if err := requireSkillReviewClear(ctx, tx, run); err != nil {
			return err
		}
		if err := quiescentRun(ctx, tx, id); err != nil {
			return err
		}
		steps, err := tx.ReadSteps(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		step, err := skillReviewReadyStep(steps)
		if err != nil {
			return err
		}
		if err := restoreBudgetWorkspace(ctx, tx, run, step); err != nil {
			return err
		}
		facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}
		if err := domain.CheckRunTransition(run.Status, domain.RunActive, facts); err != nil {
			return err
		}
		run.Status, run.WaitReason = domain.RunActive, ""
		if err := tx.CASRun(ctx, run, version); err != nil {
			return err
		}
		if err := tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "skill_review.resumed", EntityID: string(step.ID), Payload: actor, CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		run.Version++
		result = run
		return nil
	})
	return result, err
}

func skillReviewReadyStep(steps []domain.Step) (domain.Step, error) {
	for _, s := range steps {
		if s.Status == domain.StepAccepted {
			continue
		}
		if s.Status != domain.StepReady || !s.Spec.Mutable {
			return domain.Step{}, domain.ErrConflict
		}
		return s, nil
	}
	return domain.Step{}, domain.ErrConflict
}

func (s *Service) pendingSkillReview(ctx context.Context, run domain.Run) (*domain.EvolutionFinding, error) {
	if run.Status != domain.RunWaiting || run.WaitReason != "skill_review" {
		return nil, nil
	}
	var finding *domain.EvolutionFinding
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		finding, err = blockingSkillReview(ctx, tx, run)
		return err
	})
	return finding, err
}
