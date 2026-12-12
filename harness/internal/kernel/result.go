package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"slices"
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
		if !canReadValidatedResult(run) {
			return domain.ErrConflict
		}
		plan, err := tx.ReadPlan(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		steps, err := tx.ReadSteps(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		step, err := validatedResultStep(run, plan.Plan, steps)
		if err != nil {
			return err
		}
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
		if err := evaluatorCandidateSource(ctx, tx, step, candidate); err != nil {
			return err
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
	return candidate.Target.Kind == domain.TargetCommit && candidate.Target.Valid() && candidate.Target.Commit.RepoID == run.Request.RepoID && acceptedBinding(run, plan, step, candidate, batch)
}

// Reconstruct the required evidence inventory from the accepted step, never
// from the possibly incomplete list in a persisted PASS.
func acceptedBinding(run domain.Run, plan domain.Plan, step domain.Step, c domain.Candidate, b domain.EvaluationBatch) bool {
	if c.StepID != step.ID || c.PlanRevision != run.PlanRevision || !c.Target.Equal(b.Target) || b.Generation != c.Generation {
		return false
	}
	if b.ID != step.CurrentBatchID || b.RunID != run.ID || b.StepID != step.ID || b.PlanRevision != run.PlanRevision || b.ContractHash != plan.ContractHash {
		return false
	}
	if b.Status != "finished" || b.Result.Result != domain.Pass || b.SourceChanged || b.ReviewDeferred != step.Spec.ReviewDeferred {
		return false
	}
	if !batchMatchesStep(b, step) {
		return false
	}
	outcome, complete := b.CheckOutcome()
	return complete && outcome.Result == domain.Pass && boundChecks(b)
}
func batchMatchesStep(b domain.EvaluationBatch, step domain.Step) bool {
	return !(!slices.Equal(b.Roles, step.Spec.RequiredRoles) || !slices.Equal(b.Requirements, step.Spec.Requirements) || !slices.EqualFunc(b.Checks, step.Spec.Checks, func(a, z domain.CheckSpec) bool { return reflect.DeepEqual(a, z) }))
}
func boundChecks(b domain.EvaluationBatch) bool {
	seen := map[string]bool{}
	for _, r := range b.CheckResults {
		if seen[r.ID] || !r.Target.Equal(b.Target) || !r.Verdict.Valid() || !r.Output.Valid() {
			return false
		}
		if !slices.ContainsFunc(b.Checks, func(c domain.CheckSpec) bool { return c.ID == r.ID && c.DefinitionHash == r.DefinitionHash }) {
			return false
		}
		seen[r.ID] = true
	}
	return true
}

func validatedResultStep(run domain.Run, plan domain.Plan, steps []domain.Step) (domain.Step, error) {
	var empty domain.Step
	if len(steps) == 0 || len(steps) != len(plan.Steps) {
		return empty, domain.ErrConflict
	}
	for i, step := range steps {
		if step.RunID != run.ID || step.PlanRevision != run.PlanRevision || step.Ordinal != i || step.Status != domain.StepAccepted || !reflect.DeepEqual(step.Spec, plan.Steps[i]) {
			return empty, domain.ErrConflict
		}
	}
	last := steps[len(steps)-1]
	switch plan.Workflow {
	case "quick-code", "quick-document":
		if len(steps) != 1 || last.Spec.Kind != domain.StepWork {
			return empty, domain.ErrConflict
		}
	case "dev-feature":
		if plan.Phase != "execution" || plan.Development == nil || last.Spec.Kind != domain.StepGate || last.Spec.Name != "final" || last.Spec.Mutable || last.Spec.ReviewDeferred || len(last.Spec.RequiredRoles) != 2 || !slices.ContainsFunc(last.Spec.Checks, func(c domain.CheckSpec) bool { return c.Required }) {
			return empty, domain.ErrConflict
		}
		if err := plan.Validate(); err != nil {
			return empty, err
		}
	default:
		return empty, domain.ErrUnsupported
	}
	return last, nil
}

// A synced Run exposes its local result while waiting for a separate remote
// action. The result is not a terminal outcome or an integration assertion.
func canReadValidatedResult(run domain.Run) bool {
	if run.CancelRequested {
		return false
	}
	switch run.Request.Goal {
	case domain.GoalValidated:
		return run.Status == domain.RunDone
	case domain.GoalSynced, domain.GoalPRReady, domain.GoalMerged:
		return run.Status == domain.RunActive || run.Status == domain.RunWaiting || run.Status == domain.RunDone
	default:
		return false
	}
}
