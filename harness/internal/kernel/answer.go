package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type AnswerResult struct {
	RunID     domain.RunID            `json:"run_id"`
	Artifact  domain.ArtifactDelivery `json:"artifact"`
	Reference domain.ArtifactRef      `json:"reference"`
	Source    *domain.SourceBinding   `json:"source,omitempty"`
}

// ReadAnswer follows the accepted candidate owned by this Run. Arbitrary artifact
// IDs never become a general evidence-store read capability for a caller.
func (s *Service) ReadAnswer(ctx context.Context, id domain.RunID, actor string) (AnswerResult, error) {
	var result AnswerResult
	var candidate domain.Candidate
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		if run.Status != domain.RunDone || run.Request.Goal != domain.GoalAnswer {
			return domain.ErrConflict
		}
		plan, err := tx.ReadPlan(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		if plan.Plan.Workflow != "inquiry" {
			return domain.ErrUnsupported
		}
		steps, err := tx.ReadSteps(ctx, id, run.PlanRevision)
		if err != nil {
			return err
		}
		if len(steps) != 1 || steps[0].Status != domain.StepAccepted {
			return domain.ErrConflict
		}
		candidate, err = tx.ReadCandidate(ctx, steps[0].ID)
		if err != nil {
			return err
		}
		if candidate.AttemptID != steps[0].CurrentAttemptID || candidate.PlanRevision != run.PlanRevision || candidate.Target.Kind != domain.TargetArtifact {
			return domain.ErrConflict
		}
		result.Reference, err = tx.ReadArtifact(ctx, candidate.Target.Artifact.ID)
		if err != nil {
			return err
		}
		result.RunID = id
		result.Source = plan.Plan.Source.Clone()
		return nil
	})
	if err != nil {
		return result, err
	}
	if err := s.verifyInquiryArtifact(ctx, candidate); err != nil {
		return result, err
	}
	raw, err := s.evidence.Read(ctx, candidate.Report)
	if err != nil {
		return result, err
	}
	report, err := domain.ParseWorkerReport(raw)
	if err != nil {
		return result, err
	}
	result.Artifact = *report.Artifact
	return result, nil
}
