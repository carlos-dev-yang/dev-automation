package kernel

import (
	"context"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func readGateFailure(ctx context.Context, tx ports.StateTx, run domain.Run, step domain.Step) (domain.GateFailure, error) {
	var result domain.GateFailure
	if step.RunID != run.ID || step.PlanRevision != run.PlanRevision || (step.Status != domain.StepRejected && step.Status != domain.StepErrored) {
		return result, domain.ErrConflict
	}
	plan, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return result, err
	}
	if !validRecoveryFailureKind(step, plan.Plan) {
		return result, domain.ErrConflict
	}
	if step.Ordinal < 0 || step.Ordinal >= len(plan.Plan.Steps) || !reflect.DeepEqual(step.Spec, plan.Plan.Steps[step.Ordinal]) {
		return result, domain.ErrConflict
	}
	batch, err := tx.ReadBatch(ctx, step.CurrentBatchID)
	if err != nil {
		return result, err
	}
	if batch.RunID != run.ID || batch.StepID != step.ID || batch.PlanRevision != run.PlanRevision || batch.ContractHash != plan.Plan.ContractHash || batch.Status != "finished" || !batch.Result.Result.Valid() || batch.Result.Result == domain.Pass || ((batch.Result.Result == domain.Fail) != (step.Status == domain.StepRejected)) {
		return result, domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, step.ID)
	if err != nil {
		return result, err
	}
	if !candidate.Target.Valid() || !candidate.Target.Equal(batch.Target) || candidate.Generation != batch.Generation || candidate.PlanRevision != run.PlanRevision {
		return result, domain.ErrConflict
	}
	if err := recoveryFailureProducer(ctx, tx, step, candidate); err != nil {
		return result, err
	}
	if err := batchQuiescent(ctx, tx, batch); err != nil {
		return result, err
	}
	return domain.GateFailure{Reports: gateFailureReports(batch), RunID: run.ID, StepID: step.ID, StepName: step.Spec.Name, PlanRevision: run.PlanRevision, BatchID: batch.ID, BatchVersion: batch.Version, Candidate: candidate, Result: batch.Result, Checks: batch.CheckResults, SourceChanged: batch.SourceChanged}, nil
}

func gateFailureReports(batch domain.EvaluationBatch) []domain.ArtifactRef {
	var refs []domain.ArtifactRef
	for _, member := range batch.Members {
		if member.Report.Valid() {
			refs = append(refs, member.Report)
		}
	}
	return refs
}

func (s *Service) waitForRecoveryBoundary(ctx context.Context, tx ports.StateTx, step domain.Step, reason string) error {
	run, err := tx.ReadRun(ctx, step.RunID)
	if err != nil {
		return err
	}
	if run.CancelRequested || (run.Status != domain.RunActive && (run.Status != domain.RunWaiting || run.WaitReason != reason)) {
		return domain.ErrConflict
	}
	failure, err := readGateFailure(ctx, tx, run, step)
	if err != nil {
		return err
	}
	producer, err := tx.ReadAttempt(ctx, failure.Candidate.AttemptID)
	if err != nil {
		return err
	}
	if err := checkLease(ctx, tx, producer); err != nil {
		return err
	}
	// Waiting grants no new execution. Retain even historical unknown starts once
	// their producers are closed; recovery must verify proof before any new claim.
	if _, err := developmentQuiescent(ctx, tx, run.ID); err != nil {
		return err
	}
	if run.Status == domain.RunWaiting {
		return nil
	}
	if err := domain.CheckRunTransition(run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: reason}); err != nil {
		return err
	}
	run.Status, run.WaitReason = domain.RunWaiting, reason
	if err := tx.CASRun(ctx, run, run.Version); err != nil {
		return err
	}
	raw, err := domain.EncodeStrict(failure)
	if err != nil {
		return err
	}
	kind := "verification.recovery_waiting"
	if reason == "recovery" {
		kind = "verification.recovery_queued"
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: kind, EntityID: failure.BatchID, Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()})
}

func (s *Service) pendingGateFailure(ctx context.Context, run domain.Run) (*domain.GateFailure, error) {
	var result *domain.GateFailure
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = readPendingGateFailure(ctx, tx, run)
		return err
	})
	return result, err
}

func readPendingGateFailure(ctx context.Context, tx ports.StateTx, run domain.Run) (*domain.GateFailure, error) {
	if run.Status != domain.RunWaiting || (run.WaitReason != "decision" && run.WaitReason != "recovery") {
		return nil, nil
	}
	current, err := tx.ReadRun(ctx, run.ID)
	if err != nil {
		return nil, err
	}
	if current.Version != run.Version {
		return nil, domain.ErrConflict
	}
	steps, err := tx.ReadSteps(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return nil, err
	}
	plan, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return nil, err
	}
	for _, step := range steps {
		if !validRecoveryFailureKind(step, plan.Plan) || (step.Status != domain.StepRejected && step.Status != domain.StepErrored) {
			continue
		}
		failure, err := readGateFailure(ctx, tx, current, step)
		if err != nil {
			return nil, err
		}
		return &failure, nil
	}
	return nil, nil
}

func developmentWork(step domain.Step, plan domain.Plan) bool {
	return step.Spec.Kind == domain.StepWork && step.Spec.Mutable && plan.Workflow == "dev-feature" && plan.Phase == "execution"
}
func validRecoveryFailureKind(step domain.Step, plan domain.Plan) bool {
	if step.Spec.Kind == domain.StepGate {
		return step.CurrentAttemptID == ""
	}
	return (developmentWork(step, plan) || (plan.Workflow == "dev-feature" && plan.Phase == "planning" && step.Spec.Kind == domain.StepPlan)) && step.CurrentAttemptID != ""
}
func recoveryFailureProducer(ctx context.Context, tx ports.StateTx, step domain.Step, candidate domain.Candidate) error {
	if step.Spec.Kind == domain.StepWork && candidate.Target.Kind != domain.TargetCommit {
		return domain.ErrConflict
	}
	if err := evaluatorCandidateSource(ctx, tx, step, candidate); err != nil {
		return err
	}
	producer, err := tx.ReadAttempt(ctx, candidate.AttemptID)
	if err != nil {
		return err
	}
	if producer.RunID != step.RunID || producer.PlanRevision != step.PlanRevision || producer.BatchID != "" || producer.Status != domain.AttemptExited || !producer.CleanupComplete || producer.WorkspaceID != step.Spec.WorkspaceID || producer.Generation != candidate.Generation {
		return domain.ErrConflict
	}
	return nil
}
