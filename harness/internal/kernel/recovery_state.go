package kernel

import (
	"context"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type recoveryState struct {
	Run       domain.Run
	Parent    domain.Plan
	Workspace domain.Workspace
	Resource  domain.Resource
	Failure   domain.GateFailure
	Approval  developmentState
	Accepted  []domain.EvaluationBatch
	Refs      []domain.ArtifactRef
}

func readRecoveryState(ctx context.Context, tx ports.StateTx, id domain.RunID, version int64, source domain.DevelopmentRecoverySource) (recoveryState, error) {
	var x recoveryState
	var err error
	x.Run, err = tx.ReadRun(ctx, id)
	if err != nil {
		return x, err
	}
	if x.Run.Version != version || x.Run.CancelRequested || x.Run.Status != domain.RunWaiting || (x.Run.WaitReason != "decision" && x.Run.WaitReason != "recovery") || x.Run.PlanRevision != source.ParentRevision {
		return x, domain.ErrConflict
	}
	parent, err := tx.ReadPlan(ctx, id, x.Run.PlanRevision)
	if err != nil {
		return x, err
	}
	x.Parent = parent.Plan
	if err := x.Parent.Validate(); err != nil {
		return x, err
	}
	if x.Parent.Workflow != "dev-feature" || x.Parent.Phase != "execution" || x.Parent.Development == nil || source.ParentSnapshot != x.Parent.Snapshot || !source.Valid(id, x.Run.PlanRevision+1, x.Parent.BlueprintBoundary.PlanRevision) {
		return x, domain.ErrConflict
	}
	step, err := tx.ReadStep(ctx, source.Failure.StepID)
	if err != nil {
		return x, err
	}
	x.Failure, err = readGateFailure(ctx, tx, x.Run, step)
	if err != nil {
		return x, err
	}
	if !reflect.DeepEqual(x.Failure, source.Failure) {
		return x, domain.ErrConflict
	}
	if err := x.readWorkspace(ctx, tx, step); err != nil {
		return x, err
	}
	x.Approval, err = readRecoveryApproval(ctx, tx, x.Run, x.Parent)
	if err != nil {
		return x, err
	}
	x.Approval.ClosedStarts, err = developmentQuiescent(ctx, tx, id)
	if err != nil {
		return x, err
	}
	if err := x.collectAccepted(ctx, tx, step); err != nil {
		return x, err
	}
	x.Refs = append(x.Refs, source.EvidenceRefs()...)
	return x, nil
}

// The original activated execution plan and accepted Gate 0 remain the authority.
// A recovery proposal cannot self-assert a different Blueprint or approval.
func readRecoveryApproval(ctx context.Context, tx ports.StateTx, run domain.Run, parent domain.Plan) (developmentState, error) {
	var x developmentState
	source := parent.Development
	revision := parent.BlueprintBoundary.PlanRevision
	initial, err := tx.ReadPlan(ctx, run.ID, revision+1)
	if err != nil {
		return x, err
	}
	if initial.Plan.Recovery != nil || initial.Plan.Phase != "execution" || !reflect.DeepEqual(initial.Plan.Development, source) || !reflect.DeepEqual(initial.Plan.BlueprintBoundary, parent.BlueprintBoundary) {
		return x, domain.ErrConflict
	}
	planning, err := tx.ReadPlan(ctx, run.ID, revision)
	if err != nil {
		return x, err
	}
	if planning.Plan.Snapshot != source.PlanningSnapshot {
		return x, domain.ErrConflict
	}
	for _, candidate := range []domain.Candidate{source.Frame.Candidate, source.Blueprint.Candidate} {
		step, err := tx.ReadStep(ctx, candidate.StepID)
		if err != nil {
			return x, err
		}
		actual, err := tx.ReadCandidate(ctx, step.ID)
		if err != nil {
			return x, err
		}
		if step.RunID != run.ID || step.Status != domain.StepAccepted || step.PlanRevision != revision || !reflect.DeepEqual(actual, candidate) {
			return x, domain.ErrConflict
		}
		if err := acceptedProgressBatch(ctx, tx, step, actual, planning.Plan); err != nil {
			return x, err
		}
		x.Refs = append(x.Refs, actual.Manifest, actual.Report)
	}
	x.Gate, err = tx.ReadBatch(ctx, source.GateBatchID)
	if err != nil {
		return x, err
	}
	if x.Gate.Version != source.GateBatchVersion || x.Gate.StepID != source.Blueprint.Candidate.StepID || !x.Gate.Target.Equal(source.Blueprint.Candidate.Target) || x.Gate.SourceChanged {
		return x, domain.ErrConflict
	}
	x.Refs = append(x.Refs, source.PlanningSnapshot, source.Frame.Body, source.Blueprint.Body)
	return x, nil
}

func (x *recoveryState) collectAccepted(ctx context.Context, tx ports.StateTx, failed domain.Step) error {
	steps, err := tx.ReadSteps(ctx, x.Run.ID, x.Run.PlanRevision)
	if err != nil {
		return err
	}
	if len(steps) != len(x.Parent.Steps) {
		return domain.ErrConflict
	}
	for i, step := range steps {
		if step.Ordinal != i || !reflect.DeepEqual(step.Spec, x.Parent.Steps[i]) {
			return domain.ErrConflict
		}
		if i == failed.Ordinal {
			if step.ID != failed.ID {
				return domain.ErrConflict
			}
			continue
		}
		if i > failed.Ordinal {
			if step.Status != domain.StepPending {
				return domain.ErrConflict
			}
			continue
		}
		if step.Status != domain.StepAccepted {
			return domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, step.ID)
		if err != nil {
			return err
		}
		if err := acceptedProgressBatch(ctx, tx, step, candidate, x.Parent); err != nil {
			return err
		}
		if err := evaluatorCandidateSource(ctx, tx, step, candidate); err != nil {
			return err
		}
		batch, err := tx.ReadBatch(ctx, step.CurrentBatchID)
		if err != nil {
			return err
		}
		if batch.SourceChanged {
			return domain.ErrConflict
		}
		x.Accepted = append(x.Accepted, batch)
		x.Refs = append(x.Refs, candidate.Manifest, candidate.Report)
		for _, check := range batch.CheckResults {
			x.Refs = append(x.Refs, check.Output)
		}
		for _, member := range batch.Members {
			x.Refs = append(x.Refs, member.Report)
		}
	}
	return nil
}

func (s *Service) verifyRecoveryEvidence(ctx context.Context, x recoveryState) error {
	if err := s.verifyDevelopmentEvidence(ctx, x.Approval); err != nil {
		return err
	}
	if err := s.verifyEvidence(ctx, x.Refs...); err != nil {
		return err
	}
	for _, batch := range x.Accepted {
		result, err := s.verificationOutcome(ctx, batch, false)
		if err != nil {
			return err
		}
		if result.Result != domain.Pass {
			return domain.ErrEvidenceUnavailable
		}
	}
	return nil
}

func (x *recoveryState) readWorkspace(ctx context.Context, tx ports.StateTx, step domain.Step) error {
	producer, err := tx.ReadAttempt(ctx, x.Failure.Candidate.AttemptID)
	if err != nil {
		return err
	}
	if err := checkLease(ctx, tx, producer); err != nil {
		return err
	}
	x.Workspace, err = tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
	if err != nil {
		return err
	}
	if x.Workspace.Reservation != "held" || x.Workspace.Lifecycle != "active" || x.Workspace.OwnerRunID != x.Run.ID || x.Workspace.Generation != x.Failure.Candidate.Generation {
		return domain.ErrConflict
	}
	x.Resource, err = ownedWorktree(ctx, tx, x.Run, x.Workspace)
	if err != nil {
		return err
	}
	if !x.Resource.Worktree.Valid(x.Run.ID) || x.Resource.Kind != "worktree" || x.Resource.Ownership != "exclusive" {
		return domain.ErrConflict
	}
	return nil
}
