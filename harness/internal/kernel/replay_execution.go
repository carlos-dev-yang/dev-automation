package kernel

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithReplayEnvironments(environments []domain.ReplayEnvironment) Option {
	return func(s *Service) { s.replayEnvironments = slices.Clone(environments) }
}
func (s *Service) replayBasis(ctx context.Context, tx ports.StateTx, actor string, c domain.ReplayStartCommand) (domain.ReplayPlan, *domain.ReplayExecution, error) {
	var p domain.ReplayPlan
	p, err := tx.ReadReplayPlan(ctx, c.PlanID)
	if err != nil {
		return p, nil, err
	}
	project, err := tx.ReadProject(ctx, p.ProjectID)
	if err != nil {
		return p, nil, err
	}
	if project.Owner != actor || p.Actor != actor {
		return p, nil, domain.ErrUnauthorized
	}
	prior, err := tx.FindReplayExecution(ctx, c.PlanID, c.CommandID)
	if err == nil {
		if prior.Actor != actor || !reflect.DeepEqual(prior.Command, c) {
			return p, nil, domain.ErrConflict
		}
		return p, &prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return p, nil, err
	}
	proposal, err := tx.ReadImprovementProposal(ctx, p.Command.ProposalID)
	if err != nil {
		return p, nil, err
	}
	related := false
	for _, v := range proposal.Command.Findings {
		f, err := tx.ReadEvolutionFinding(ctx, v.ID)
		if err != nil {
			return p, nil, err
		}
		if f.Version != v.Version || f.Owner != actor || f.ProjectID != p.ProjectID {
			return p, nil, domain.ErrConflict
		}
		funded, err := findingSharesBudgetRoot(ctx, tx, f, c.Parent.RunID)
		if err != nil {
			return p, nil, err
		}
		related = related || funded
	}
	if !related {
		return p, nil, domain.ErrInvalidRequest
	}
	return p, nil, nil
}

func (s *Service) StartReplay(ctx context.Context, actor string, c domain.ReplayStartCommand) (domain.ReplayExecution, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ReplayExecution{}, err
	}
	if !c.Valid() {
		return domain.ReplayExecution{}, domain.ErrInvalidRequest
	}
	var plan domain.ReplayPlan
	var prior *domain.ReplayExecution
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		plan, prior, err = s.replayBasis(ctx, tx, actor, c)
		return err
	})
	if err != nil {
		return domain.ReplayExecution{}, err
	}
	if prior != nil {
		return *prior, nil
	}
	cases, err := s.prepareReplayCases(ctx, plan, c)
	if err != nil {
		return domain.ReplayExecution{}, err
	}
	result := domain.ReplayExecution{ID: rand.Text(), ProjectID: plan.ProjectID, Actor: actor, Command: c, Slots: []domain.ReplaySlot{}, CreatedAt: s.now().UnixMilli()}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, prior, err := s.replayBasis(ctx, tx, actor, c)
		if err != nil {
			return err
		}
		if prior != nil {
			result = *prior
			return nil
		}
		if !reflect.DeepEqual(current, plan) {
			return domain.ErrConflict
		}
		parent, err := tx.ReadRun(ctx, c.Parent.RunID)
		if err != nil {
			return err
		}
		if parent.Version != c.Parent.ExpectedVersion {
			return domain.ErrConflict
		}
		project, err := tx.ReadProject(ctx, plan.ProjectID)
		if err != nil {
			return err
		}
		var slots int64
		for _, selected := range plan.Spec.Cases {
			slots += int64(selected.Iterations) * 2
		}
		for _, selected := range plan.Spec.Cases {
			input := cases[selected.CaseID]
			for _, arm := range []string{"baseline", "candidate"} {
				conditions, sources := plan.Spec.Baseline, c.BaselineSources
				if arm == "candidate" {
					conditions, sources = plan.Spec.Candidate, c.CandidateSources
				}
				for iteration := 1; iteration <= selected.Iterations; iteration++ {
					parent, err = tx.ReadRun(ctx, c.Parent.RunID)
					if err != nil {
						return err
					}
					binding := &domain.ReplayBinding{ExecutionID: result.ID, PlanID: plan.ID, CaseID: selected.CaseID, Arm: arm, Iteration: iteration, Calls: plan.Spec.MaxCalls / slots, ElapsedMillis: plan.Spec.MaxElapsedMillis / slots, Conditions: conditions}
					req := domain.IntakeRequest{Actor: actor, Source: "replay", ExternalKey: fmt.Sprintf("%s/%s/%s/%d", result.ID, selected.CaseID, arm, iteration), ProjectID: plan.ProjectID, RepoID: project.RepoID, Text: input, Goal: domain.GoalAnswer, Attachments: []domain.Attachment{}, Replay: binding, BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: c.Parent.Reason}, Routing: &domain.RoutingRequest{Grade: c.Grade, RiskReviewed: true, Assessment: domain.TaskAssessment{Intent: "inquiry", RequirementsClear: true, SingleSlice: true, Paths: []string{}, RiskFlags: []string{}}}}
					if err := req.Validate(); err != nil {
						return err
					}
					child, err := s.submitAdmittedRun(ctx, tx, req, sources)
					if err != nil {
						return err
					}
					result.Slots = append(result.Slots, domain.ReplaySlot{CaseID: selected.CaseID, Arm: arm, Iteration: iteration, RunID: child.ID})
				}
			}
		}
		return tx.InsertReplayExecution(ctx, result)
	})
	if err != nil {
		return domain.ReplayExecution{}, err
	}
	return result, nil
}

func (s *Service) prepareReplayCases(ctx context.Context, p domain.ReplayPlan, c domain.ReplayStartCommand) (map[string]string, error) {
	if err := p.Spec.Validate(); err != nil {
		return nil, err
	}
	for _, arm := range []struct {
		conditions domain.ReplayConditions
		sources    []domain.TrustSourceRef
	}{{p.Spec.Baseline, c.BaselineSources}, {p.Spec.Candidate, c.CandidateSources}} {
		if err := s.verifyReplayArm(ctx, p.ProjectID, arm.conditions, arm.sources); err != nil {
			return nil, err
		}
	}
	inputs := map[string]string{}
	for _, selected := range p.Spec.Cases {
		var sample domain.EvolutionCase
		err := s.store.Transact(ctx, func(tx ports.StateTx) error {
			var err error
			sample, err = tx.ReadEvolutionCase(ctx, selected.CaseID)
			return err
		})
		if err != nil {
			return nil, err
		}
		if sample.ProjectID != p.ProjectID || sample.CommandHash != selected.CaseHash || !reflect.DeepEqual(sample.Expected, selected.Expected) {
			return nil, domain.ErrConflict
		}
		if len(sample.Assertions) == 0 || !domain.ValidReplayAssertions(sample.Assertions, sample.Expected) || sample.ExternalMode != "none" || len(sample.Fixtures) != 0 || sample.Environment != p.Spec.Baseline.Environment || sample.Environment != p.Spec.Candidate.Environment {
			return nil, domain.ErrUnsupported
		}
		if err := s.verifyEvidence(ctx, sample.Input); err != nil {
			return nil, err
		}
		raw, err := s.evidence.Read(ctx, sample.Input)
		if err != nil {
			return nil, err
		}
		if len(raw) > 65536 {
			return nil, domain.ErrInvalidRequest
		}
		inputs[sample.ID] = string(raw)
	}
	return inputs, nil
}
func (s *Service) verifyReplayArm(ctx context.Context, project string, c domain.ReplayConditions, sources []domain.TrustSourceRef) error {
	if c.Workflow != "inquiry" || !slices.ContainsFunc(s.replayEnvironments, func(e domain.ReplayEnvironment) bool {
		return e.ID == c.Environment && e.ProjectID == project && e.Adapter == c.Adapter && e.AdapterVersion == c.AdapterVersion && e.ExternalMode == "none"
	}) {
		return domain.ErrUnsupported
	}
	if s.trustValidator == nil {
		return domain.ErrUnsupported
	}
	seen := map[string]bool{}
	for _, ref := range sources {
		expected := c.PolicyVersion
		if ref.Kind == "skills" {
			expected = c.SkillVersion
		} else if ref.Kind != "settings" {
			return domain.ErrInvalidRequest
		}
		if seen[ref.Kind] || ref.Generation <= 0 || (ref.Scope != "global" && ref.Scope != project) || ref.Snapshot.ID != expected {
			return domain.ErrInvalidRequest
		}
		seen[ref.Kind] = true
		if err := s.verifyEvidence(ctx, ref.Snapshot); err != nil {
			return err
		}
		if err := s.trustValidator.Validate(ctx, ref.Kind, ref.Scope, ref.Snapshot); err != nil {
			return err
		}
	}
	if len(seen) != 2 {
		return domain.ErrInvalidRequest
	}
	return nil
}
func (s *Service) ReadReplayExecution(ctx context.Context, actor, id string) (domain.ReplayExecution, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.ReplayExecution{}, err
	}
	var result domain.ReplayExecution
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = tx.ReadReplayExecution(ctx, id)
		if err != nil {
			return err
		}
		project, err := tx.ReadProject(ctx, result.ProjectID)
		if err != nil {
			return err
		}
		if result.Actor != actor || project.Owner != actor {
			return domain.ErrUnauthorized
		}
		return nil
	})
	if err != nil {
		return domain.ReplayExecution{}, err
	}
	return result, nil
}

func (s *Service) checkReplayCapacity(ctx context.Context, tx ports.StateTx, r domain.Run) error {
	b := r.Request.Replay
	if b == nil {
		return nil
	}
	if err := s.verifyReplayEnvironment(r.Request.ProjectID, b.Conditions); err != nil {
		return err
	}
	attempts, err := tx.Attempts(ctx, r.ID)
	if err != nil {
		return err
	}
	if int64(len(attempts)) >= b.Calls {
		return domain.ErrBudgetExhausted
	}
	return nil
}
func (s *Service) verifyReplayEnvironment(project string, c domain.ReplayConditions) error {
	if c.Workflow != "inquiry" || !slices.ContainsFunc(s.replayEnvironments, func(e domain.ReplayEnvironment) bool {
		return e.ID == c.Environment && e.ProjectID == project && e.Adapter == c.Adapter && e.AdapterVersion == c.AdapterVersion && e.ExternalMode == "none"
	}) {
		return domain.ErrUnsupported
	}
	return nil
}

// CancelReplay reuses ordinary Run stop/collection/finalization. Repeating a
// partial cancellation never starts a new replay or resets its budget.
func (s *Service) CancelReplay(ctx context.Context, actor, id string) (domain.ReplayExecution, error) {
	result, err := s.ReadReplayExecution(ctx, actor, id)
	if err != nil {
		return result, err
	}
	for _, slot := range result.Slots {
		if err := s.Cancel(ctx, slot.RunID, actor); err != nil {
			return domain.ReplayExecution{}, err
		}
	}
	return result, nil
}
