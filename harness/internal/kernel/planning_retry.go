package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"strings"
)

func WithPlanningRetries(p ports.PlanningRetryBuilder) Option {
	return func(s *Service) { s.planningRetries = p }
}

type planningRetryState struct {
	run    domain.Run
	plan   domain.Plan
	source domain.PlanningRetrySource
}

func readPlanningRetryState(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.PlanningRetryCommand) (planningRetryState, error) {
	var x planningRetryState
	r, err := tx.ReadRun(ctx, id)
	if err != nil {
		return x, err
	}
	if actor != "" && r.Request.Actor != actor {
		return x, domain.ErrUnauthorized
	}
	if r.Version != c.ExpectedVersion || r.CancelRequested || r.Status != domain.RunWaiting || r.WaitReason != "decision" {
		return x, domain.ErrConflict
	}
	if err := requireSkillReviewAcknowledged(ctx, tx, r); err != nil {
		return x, err
	}
	record, err := tx.ReadPlan(ctx, id, r.PlanRevision)
	if err != nil {
		return x, err
	}
	if record.Plan.Workflow != "dev-feature" || record.Plan.Phase != "planning" {
		return x, domain.ErrUnsupported
	}
	count, err := tx.CountPlanningRetries(ctx, id)
	if err != nil {
		return x, err
	}
	if count >= 3 {
		return x, domain.ErrRecoveryExhausted
	}
	step, err := tx.ReadStep(ctx, c.StepID)
	if err != nil {
		return x, err
	}
	failure, err := readGateFailure(ctx, tx, r, step)
	if err != nil {
		return x, err
	}
	if failure.SourceChanged {
		return x, domain.ErrConflict
	}
	if err := quiescentRun(ctx, tx, id); err != nil {
		return x, err
	}
	return planningRetryState{run: r, plan: record.Plan, source: domain.PlanningRetrySource{Command: c, Actor: actor, Count: count + 1, ParentRevision: r.PlanRevision, ParentSnapshot: record.Plan.Snapshot, Failure: failure}}, nil
}
func retryReceipt(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.PlanningRetryCommand) (domain.PlanRecord, error) {
	r, err := tx.ReadRun(ctx, id)
	if err != nil {
		return domain.PlanRecord{}, err
	}
	if actor != "" && r.Request.Actor != actor {
		return domain.PlanRecord{}, domain.ErrUnauthorized
	}
	p, err := tx.FindPlanningRetry(ctx, id, c.CommandID)
	if err != nil {
		return p, err
	}
	if p.Plan.PlanningRetry == nil || p.Plan.PlanningRetry.Actor != actor || !reflect.DeepEqual(p.Plan.PlanningRetry.Command, c) {
		return p, domain.ErrConflict
	}
	return p, nil
}
func (s *Service) RetryPlanning(ctx context.Context, id domain.RunID, actor string, c domain.PlanningRetryCommand) (domain.PlanRecord, error) {
	var result domain.PlanRecord
	if c.CommandID == "" || c.StepID == "" || c.ExpectedVersion <= 0 || strings.TrimSpace(c.Reason) == "" {
		return result, domain.ErrInvalidRequest
	}
	var x planningRetryState
	existing := false
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = retryReceipt(ctx, tx, id, actor, c)
		if err == nil {
			existing = true
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		x, err = readPlanningRetryState(ctx, tx, id, actor, c)
		return err
	})
	if err != nil || existing {
		return result, err
	}
	if s.planningRetries == nil || s.inputs == nil {
		return result, domain.ErrUnsupported
	}
	if err := s.verifyCandidateEvidence(ctx, x.source.Failure.Candidate); err != nil {
		return result, err
	}
	if err := s.verifyEvidence(ctx, x.source.Failure.Reports...); err != nil {
		return result, err
	}
	batch, err := s.store.ReadBatch(ctx, x.source.Failure.BatchID)
	if err != nil {
		return result, err
	}
	outcome, err := s.verificationOutcome(ctx, batch, false)
	if err != nil {
		return result, err
	}
	if outcome.Result == domain.Pass {
		return result, domain.ErrConflict
	}
	plan, err := s.planningRetries.CompilePlanningRetry(ctx, x.run, x.plan, x.source)
	if err != nil {
		return result, err
	}
	next := x.run
	next.PlanRevision++
	if err := validatePlanningRetryProposal(ctx, s.inputs, next, x, plan); err != nil {
		return result, err
	}
	steps, err := developmentSteps(plan)
	if err != nil {
		return result, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		return s.activatePlanningRetry(ctx, tx, id, actor, c, x, next, plan, steps, &result)
	})
	return result, err
}
func validatePlanningRetryProposal(ctx context.Context, inputs ports.ExecutionInputProvider, next domain.Run, x planningRetryState, plan domain.Plan) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	if plan.Workflow != x.plan.Workflow || plan.Phase != "planning" || !reflect.DeepEqual(plan.PlanningRetry, &x.source) || plan.BudgetCalls != x.plan.BudgetCalls || plan.GateReserve != x.plan.GateReserve || plan.ModelTimeBudgetMillis != x.plan.ModelTimeBudgetMillis || plan.ModelTimeGateReserveMillis != x.plan.ModelTimeGateReserveMillis {
		return domain.ErrConflict
	}
	for _, step := range plan.Steps {
		if step.WorkspaceID != x.plan.Steps[0].WorkspaceID {
			return domain.ErrConflict
		}
	}
	return inputs.ValidatePlan(ctx, next, plan)
}

func (s *Service) activatePlanningRetry(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.PlanningRetryCommand, x planningRetryState, next domain.Run, plan domain.Plan, steps []domain.Step, result *domain.PlanRecord) error {
	prior, err := retryReceipt(ctx, tx, id, actor, c)
	if err == nil {
		*result = prior
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	current, err := readPlanningRetryState(ctx, tx, id, actor, c)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current, x) {
		return domain.ErrConflict
	}
	producer, err := tx.ReadAttempt(ctx, x.source.Failure.Candidate.AttemptID)
	if err != nil {
		return err
	}
	if err := restoreWorkspace(ctx, tx, producer); err != nil {
		return err
	}
	if err := s.activateRevision(ctx, tx, x.run, next, plan, steps); err != nil {
		return err
	}
	if err := tx.InsertPlanningRetry(ctx, id, c.CommandID, next.PlanRevision); err != nil {
		return err
	}
	raw, err := domain.EncodeStrict(x.source)
	if err != nil {
		return err
	}
	if err := tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "planning.revised", EntityID: c.CommandID, Payload: string(raw), CreatedAt: s.now().UnixMilli()}); err != nil {
		return err
	}
	*result = domain.PlanRecord{RunID: id, Revision: next.PlanRevision, Plan: plan}
	return nil
}
