package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type ValidatedResult struct {
	RunID        domain.RunID           `json:"run_id"`
	Candidate    domain.Candidate       `json:"candidate"`
	Verification domain.EvaluationBatch `json:"verification"`
}

// ReadValidatedResult delivers the accepted candidate, not the current branch
// tip, and makes no claim about remote integration or post-run cleanup success.
func (s *Service) ReadValidatedResult(ctx context.Context, id domain.RunID, actor string) (ValidatedResult, error) {
	var result ValidatedResult
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		if run.Status != domain.RunDone || run.CancelRequested || run.Request.Goal != domain.GoalValidated {
			return domain.ErrConflict
		}
		plan, err := tx.ReadPlan(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		if plan.Plan.Workflow != "quick-code" && plan.Plan.Workflow != "quick-document" {
			return domain.ErrUnsupported
		}
		steps, err := tx.ReadSteps(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		if len(steps) != 1 || steps[0].Status != domain.StepAccepted {
			return domain.ErrConflict
		}
		step := steps[0]
		candidate, err := tx.ReadCandidate(ctx, step.ID)
		if err != nil {
			return err
		}
		batch, err := tx.ReadBatch(ctx, step.CurrentBatchID)
		if err != nil {
			return err
		}
		if !validResultBinding(run, plan.Plan, step, candidate, batch) {
			return domain.ErrConflict
		}
		if err := batchQuiescent(ctx, tx, batch); err != nil {
			return err
		}
		result = ValidatedResult{RunID: id, Candidate: candidate, Verification: batch}
		return nil
	})
	if err != nil {
		return ValidatedResult{}, err
	}
	if err := s.verifyCandidateEvidence(ctx, result.Candidate); err != nil {
		return ValidatedResult{}, err
	}
	outcome, err := s.verificationOutcome(ctx, result.Verification, false)
	if err != nil {
		return ValidatedResult{}, err
	}
	if outcome.Result != domain.Pass {
		return ValidatedResult{}, domain.ErrEvidenceUnavailable
	}
	return result, nil
}

func validResultBinding(run domain.Run, plan domain.Plan, step domain.Step, candidate domain.Candidate, batch domain.EvaluationBatch) bool {
	return candidate.StepID == step.ID && candidate.AttemptID == step.CurrentAttemptID &&
		candidate.PlanRevision == run.PlanRevision && candidate.Target.Valid() && candidate.Target.Kind == domain.TargetCommit &&
		candidate.Target.Commit.RepoID == run.Request.RepoID && batch.RunID == run.ID && batch.StepID == step.ID &&
		batch.PlanRevision == run.PlanRevision && batch.Generation == candidate.Generation && batch.ContractHash == plan.ContractHash &&
		candidate.Target.Equal(batch.Target) && batch.Status == "finished" && batch.Result.Result == domain.Pass && !batch.SourceChanged
}
