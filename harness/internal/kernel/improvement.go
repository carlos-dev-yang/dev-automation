package kernel

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) admitImprovement(ctx context.Context, tx ports.StateTx, run *domain.Run) error {
	if run.Request.Improvement == nil {
		return nil
	}
	p, err := tx.ReadImprovementProposal(ctx, run.Request.Improvement.ProposalID)
	if err != nil {
		return err
	}
	project, err := tx.ReadProject(ctx, p.ProjectID)
	if err != nil {
		return err
	}
	if project.Owner != run.Request.Actor || p.Actor != run.Request.Actor {
		return domain.ErrUnauthorized
	}
	approval := domain.ImprovementAuthorization{Proposal: p}
	if !approval.ValidFor(run.Request) {
		return domain.ErrInvalidRequest
	}
	related := false
	for _, version := range p.Command.Findings {
		finding, err := tx.ReadEvolutionFinding(ctx, version.ID)
		if err != nil {
			return err
		}
		if finding.ProjectID != p.ProjectID || finding.Owner != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		if finding.Version != version.Version || finding.Status != "confirmed" || (p.Command.Kind == "skill" && finding.ConfirmedCause != "skill") {
			return domain.ErrConflict
		}
		funded, err := findingSharesBudgetRoot(ctx, tx, finding, run.ParentRunID)
		if err != nil {
			return err
		}
		related = related || funded
	}
	if !related {
		return domain.ErrInvalidRequest
	}
	run.Improvement = &approval
	return nil
}

func findingSharesBudgetRoot(ctx context.Context, tx ports.StateTx, f domain.EvolutionFinding, root domain.RunID) (bool, error) {
	if f.Source.RunID == "" {
		return false, nil
	}
	if f.Source.RunID == root {
		return true, nil
	}
	source, err := tx.ReadRun(ctx, f.Source.RunID)
	if err != nil {
		return false, err
	}
	if source.Request.Actor != f.Owner || source.Request.ProjectID != f.ProjectID {
		return false, domain.ErrUnauthorized
	}
	return source.ParentRunID == root, nil
}
