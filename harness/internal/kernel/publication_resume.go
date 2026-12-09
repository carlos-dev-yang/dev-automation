package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"slices"
	"strings"
)

func WithRevisionPlanner(p ports.PlanBuilder) Option {
	return func(s *Service) { s.revisionPlanner = p }
}

type publicationResumeState struct {
	run             domain.Run
	next            domain.Run
	plan            domain.Plan
	findingVersions []domain.FindingVersion
}

func resumePublicationState(ctx context.Context, tx ports.StateTx, actor string, p domain.Publication, c domain.PublicationResumeCommand) (publicationResumeState, error) {
	var x publicationResumeState
	r, err := tx.ReadRun(ctx, c.RunID)
	if err != nil {
		return x, err
	}
	if r.Request.Actor != actor || p.Actor != actor {
		return x, domain.ErrUnauthorized
	}
	if r.Version != c.ExpectedRunVersion || r.Status != domain.RunWaiting || r.WaitReason != "skill_review" || r.CancelRequested || r.Request.Replay != nil {
		return x, domain.ErrConflict
	}
	if p.Command.Scope != "global" && p.Command.Scope != r.Request.ProjectID {
		return x, domain.ErrUnauthorized
	}
	active, err := tx.ActiveSources(ctx, r.Request.ProjectID)
	if err != nil {
		return x, err
	}
	var adopted domain.TrustSourceRef
	for _, a := range active {
		if a.Kind == p.Command.Kind && a.Scope == p.Command.Scope && a.Generation == c.ActivationGeneration && a.Snapshot == p.Command.Snapshot {
			adopted = a
		}
	}
	if adopted.Kind == "" {
		return x, domain.ErrConflict
	}
	x.findingVersions, err = publicationResumeFindings(ctx, tx, actor, p, r)
	if err != nil {
		return x, err
	}
	if err := quiescentRun(ctx, tx, r.ID); err != nil {
		return x, err
	}
	record, err := tx.ReadPlan(ctx, r.ID, r.PlanRevision)
	if err != nil {
		return x, err
	}
	x.run, x.next, x.plan = r, r, record.Plan
	x.next.PlanRevision++
	x.next.Status, x.next.WaitReason = domain.RunPlanning, ""
	x.next.TrustSources = slices.Clone(r.TrustSources)
	replaced := false
	for i, a := range x.next.TrustSources {
		if a.Kind == adopted.Kind {
			x.next.TrustSources[i] = adopted
			replaced = true
		}
	}
	if !replaced {
		x.next.TrustSources = append(x.next.TrustSources, adopted)
	}
	return x, nil
}
func (s *Service) ResumePublication(ctx context.Context, actor string, c domain.PublicationResumeCommand) (domain.PublicationResume, error) {
	var result domain.PublicationResume
	if err := s.AuthorizeOperator(actor); err != nil {
		return result, err
	}
	if c.CommandID == "" || c.PublicationID == "" || c.RunID == "" || c.ExpectedRunVersion <= 0 || c.ActivationGeneration <= 0 || strings.TrimSpace(c.Reason) == "" {
		return result, domain.ErrInvalidRequest
	}
	p, err := s.ReadPublication(ctx, actor, c.PublicationID)
	if err != nil {
		return result, err
	}
	var x publicationResumeState
	existing := false
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		raw, err := tx.ReadPublicationApplication(ctx, p.ID, "resume", c.CommandID)
		if err == nil {
			existing = true
			return decodeResumeReplay(raw, c, actor, &result)
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		x, err = resumePublicationState(ctx, tx, actor, p, c)
		return err
	})
	if err != nil || existing {
		return result, err
	}
	plan, err := s.preparePublicationRevision(ctx, x)
	if err != nil {
		return result, err
	}
	steps, err := developmentSteps(plan)
	if err != nil {
		return result, err
	}
	result = domain.PublicationResume{Command: c, Actor: actor, PreviousRevision: x.run.PlanRevision, Revision: x.next.PlanRevision, RunVersion: x.run.Version + 1, CreatedAt: s.now().UnixMilli()}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		raw, err := tx.ReadPublicationApplication(ctx, p.ID, "resume", c.CommandID)
		if err == nil {
			return decodeResumeReplay(raw, c, actor, &result)
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		current, err := resumePublicationState(ctx, tx, actor, p, c)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, x) {
			return domain.ErrConflict
		}
		if err := resolvePublicationFindings(ctx, tx, x); err != nil {
			return err
		}
		if err := s.activateRevision(ctx, tx, x.run, x.next, plan, steps); err != nil {
			return err
		}
		rawBytes, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		if err := tx.InsertPublicationApplication(ctx, p.ID, "resume", c.CommandID, string(rawBytes)); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "skill_review.resumed", EntityID: p.ID, Payload: string(rawBytes), CreatedAt: result.CreatedAt})
	})
	return result, err
}
func decodeResumeReplay(raw string, c domain.PublicationResumeCommand, actor string, result *domain.PublicationResume) error {
	if err := domain.DecodeStrict([]byte(raw), result); err != nil {
		return err
	}
	if result.Actor != actor || !reflect.DeepEqual(result.Command, c) {
		return domain.ErrConflict
	}
	return nil
}

// activateRevision never rewrites budget ledgers or marks old evidence accepted
// under a new contract. Old plans/attempts remain immutable history.
func (s *Service) activateRevision(ctx context.Context, tx ports.StateTx, old, next domain.Run, plan domain.Plan, steps []domain.Step) error {
	calls, err := tx.ReadBudget(ctx, old.ID)
	if err != nil {
		return err
	}
	timed, err := tx.ReadModelTimeBudget(ctx, old.ID)
	if err != nil {
		return err
	}
	if plan.BudgetCalls > calls.Limit || plan.ModelTimeBudgetMillis > timed.Limit {
		return domain.ErrBudgetExhausted
	}
	if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: old.ID, Revision: next.PlanRevision, Plan: plan}); err != nil {
		return err
	}
	for _, step := range steps {
		step.RunID = old.ID
		step.PlanRevision = next.PlanRevision
		if err := tx.InsertStep(ctx, step); err != nil {
			return err
		}
	}
	if err := domain.CheckRunTransition(old.Status, domain.RunActive, domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}); err != nil {
		return err
	}
	if err := tx.ReplaceRunSources(ctx, old.ID, old.Version, next.TrustSources); err != nil {
		return err
	}
	next.Status, next.WaitReason = domain.RunActive, ""
	return tx.CASRun(ctx, next, old.Version)
}

func publicationResumeFindings(ctx context.Context, tx ports.StateTx, actor string, p domain.Publication, r domain.Run) ([]domain.FindingVersion, error) {
	var versions []domain.FindingVersion
	proposal, err := tx.ReadImprovementProposal(ctx, p.ProposalID)
	if err != nil {
		return nil, err
	}
	related := false
	for _, v := range proposal.Command.Findings {
		f, err := tx.ReadEvolutionFinding(ctx, v.ID)
		if err != nil {
			return nil, err
		}
		if f.Version != v.Version || f.Owner != actor || f.Status != "confirmed" {
			return nil, domain.ErrConflict
		}
		if f.Source.RunID == r.ID && f.ConfirmedCause == "skill" {
			related = true
		}
		versions = append(versions, v)
	}
	if !related {
		return nil, domain.ErrConflict
	}

	return versions, nil
}

func (s *Service) preparePublicationRevision(ctx context.Context, x publicationResumeState) (domain.Plan, error) {
	if s.revisionPlanner == nil || s.inputs == nil {
		return domain.Plan{}, domain.ErrUnsupported
	}
	workspace := x.plan.Steps[0].WorkspaceID
	var source domain.SourceBinding
	if x.plan.Source != nil {
		source = *x.plan.Source
	}
	plan, err := s.revisionPlanner.ProposePlan(ctx, x.next, workspace, source)
	if err != nil {
		return domain.Plan{}, err
	}
	if err := plan.Validate(); err != nil {
		return domain.Plan{}, err
	}
	if err := s.inputs.ValidatePlan(ctx, x.next, plan); err != nil {
		return domain.Plan{}, err
	}
	if plan.Workflow != x.plan.Workflow || !plan.Source.Equal(x.plan.Source) || plan.Phase == "execution" {
		return domain.Plan{}, domain.ErrConflict
	}
	for _, step := range plan.Steps {
		if step.WorkspaceID != workspace {
			return domain.Plan{}, domain.ErrConflict
		}
	}

	return plan, nil
}

func resolvePublicationFindings(ctx context.Context, tx ports.StateTx, x publicationResumeState) error {
	for _, v := range x.findingVersions {
		f, err := tx.ReadEvolutionFinding(ctx, v.ID)
		if err != nil {
			return err
		}
		if f.Source.RunID != x.run.ID {
			continue
		}
		f.Status = "resolved"
		f.Version++
		if err := tx.CASEvolutionFinding(ctx, f, v.Version); err != nil {
			return err
		}
	}
	if err := requireSkillReviewClear(ctx, tx, x.run); err != nil {
		return err
	}
	oldSteps, err := tx.ReadSteps(ctx, x.run.ID, x.run.PlanRevision)
	if err != nil {
		return err
	}
	for _, step := range oldSteps {
		if step.Status != domain.StepAccepted {
			if err := restoreBudgetWorkspace(ctx, tx, x.run, step); err != nil {
				return err
			}
			break
		}
	}

	return nil
}
