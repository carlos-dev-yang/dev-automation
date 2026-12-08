package evolution

import (
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) caseSource(ctx context.Context, f domain.EvolutionFinding, selected domain.AttemptID) (domain.CaseSource, error) {
	result := domain.CaseSource{RunID: f.Source.RunID, PlanRevision: f.Source.PlanRevision, TrustSources: []domain.TrustSourceRef{}, Missing: []string{}}
	if selected != "" && f.Source.AttemptID != "" && selected != f.Source.AttemptID {
		return result, domain.ErrConflict
	}
	if selected == "" {
		selected = f.Source.AttemptID
	}
	if result.RunID == "" {
		if selected != "" {
			return result, domain.ErrInvalidRequest
		}
		result.Missing = append(result.Missing, "source_run_unavailable")
		return result, nil
	}
	var attempt domain.Attempt
	var plan domain.Plan
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, result.RunID)
		if err != nil {
			return err
		}
		if run.Request.ProjectID != f.ProjectID || run.Request.Actor != f.Owner {
			return domain.ErrUnauthorized
		}
		result.RepoID, result.TrustSources = run.Request.RepoID, run.TrustSources
		p, err := tx.ReadPlan(ctx, run.ID, result.PlanRevision)
		if errors.Is(err, domain.ErrNotFound) {
			result.Missing = append(result.Missing, "source_plan_unavailable")
		} else if err != nil {
			return err
		} else {
			plan = p.Plan
			result.Workflow, result.WorkflowVersion, result.PlanSnapshot = plan.Workflow, plan.Version, plan.Snapshot
		}
		if selected == "" {
			result.Missing = append(result.Missing, "attempt_not_selected")
			return nil
		}
		attempt, err = tx.ReadAttempt(ctx, selected)
		if err != nil {
			return err
		}
		if attempt.RunID != run.ID || attempt.PlanRevision != result.PlanRevision {
			return domain.ErrConflict
		}
		result.AttemptID, result.Usage = attempt.ID, attempt.Usage
		result.ExecutionInput, err = tx.ReadArtifact(ctx, attempt.InputRef)
		if errors.Is(err, domain.ErrNotFound) {
			result.Missing = append(result.Missing, "execution_input_unavailable")
			return nil
		}
		return err
	})
	if err != nil {
		return result, err
	}
	if !result.PlanSnapshot.Valid() || s.evidence.Verify(ctx, result.PlanSnapshot) != nil {
		result.Missing = append(result.Missing, "plan_snapshot_unavailable")
	}
	if err := s.captureCaseBase(ctx, &result, plan); err != nil {
		return result, err
	}
	if result.ExecutionInput.Valid() {
		prepared, err := contextassembly.LoadStored(ctx, s.evidence, result.ExecutionInput)
		if err != nil {
			result.Missing = append(result.Missing, "execution_input_unavailable")
		} else {
			m := prepared.Manifest
			if !caseInputMatches(m, attempt, plan) {
				return result, domain.ErrConflict
			}
			result.Manifest = &m
			result.Contract = m.Contract
		}
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	return result, nil
}
func caseInputMatches(m domain.ExecutionInputManifest, a domain.Attempt, p domain.Plan) bool {
	b := m.Binding
	return b != nil && b.RunID == a.RunID && b.StepID == a.StepID && b.PlanRevision == a.PlanRevision && b.Role == a.Role && b.Purpose == a.Purpose && b.BatchID == a.BatchID && b.WorkspaceID == a.WorkspaceID && b.Generation == a.Generation && b.PlanHash == p.ContractHash
}
func (s *Service) captureCaseBase(ctx context.Context, result *domain.CaseSource, plan domain.Plan) error {
	if plan.Source != nil && plan.Source.Valid() {
		result.RunInitialBase = domain.KnownString{Known: true, Value: plan.Source.OID}
		result.BaseKind = "inquiry_snapshot"
		return nil
	}
	resources, err := s.store.Resources(ctx, result.RunID)
	if err != nil {
		return err
	}
	for _, r := range resources {
		if r.Kind == "worktree" && r.OwnerRunID == result.RunID && r.Worktree.Valid(result.RunID) {
			if result.RunInitialBase.Known && result.RunInitialBase.Value != r.Worktree.BaseOID {
				return domain.ErrConflict
			}
			result.RunInitialBase = domain.KnownString{Known: true, Value: r.Worktree.BaseOID}
			result.BaseKind = "run_initial_base"
		}
	}
	if !result.RunInitialBase.Known {
		result.Missing = append(result.Missing, "run_base_unavailable")
	}
	return nil
}
