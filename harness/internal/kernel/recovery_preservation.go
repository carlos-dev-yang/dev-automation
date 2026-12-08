package kernel

import (
	"context"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// Preserve historical objects explicitly even though append-only repairs normally
// keep them reachable. Independent bundle restore, not that assumption, proves
// their availability before worktree/branch retirement.
func recoveryPreservationObjects(ctx context.Context, tx ports.StateTx, run domain.Run, w domain.Workspace) ([]string, error) {
	current, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return nil, err
	}
	var objects []string
	for current.Plan.Recovery != nil {
		if err := current.Plan.Validate(); err != nil {
			return nil, err
		}
		source := current.Plan.Recovery
		if !source.Valid(run.ID, current.Revision, current.Plan.BlueprintBoundary.PlanRevision) {
			return nil, domain.ErrConflict
		}
		parent, err := tx.ReadPlan(ctx, run.ID, source.ParentRevision)
		if err != nil {
			return nil, err
		}
		if err := parent.Plan.Validate(); err != nil {
			return nil, err
		}
		if parent.Plan.Snapshot != source.ParentSnapshot || !reflect.DeepEqual(parent.Plan.Development, current.Plan.Development) || !reflect.DeepEqual(parent.Plan.BlueprintBoundary, current.Plan.BlueprintBoundary) {
			return nil, domain.ErrConflict
		}
		sequence := 1
		if parent.Plan.Recovery != nil {
			sequence = parent.Plan.Recovery.Sequence + 1
		}
		if source.Sequence != sequence {
			return nil, domain.ErrConflict
		}
		previous, err := parentPreservationObjects(ctx, tx, run, w, parent, source.Failure)
		if err != nil {
			return nil, err
		}
		objects = append(objects, previous...)
		current = parent
	}
	return objects, nil
}

func parentPreservationObjects(ctx context.Context, tx ports.StateTx, run domain.Run, w domain.Workspace, parent domain.PlanRecord, failure domain.GateFailure) ([]string, error) {
	step, err := tx.ReadStep(ctx, failure.StepID)
	if err != nil {
		return nil, err
	}
	if step.RunID != run.ID || step.PlanRevision != parent.Revision || step.Spec.WorkspaceID != w.ID || step.Spec.Name != failure.StepName || (step.Status != domain.StepRejected && step.Status != domain.StepErrored) {
		return nil, domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, step.ID)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(candidate, failure.Candidate) {
		return nil, domain.ErrConflict
	}
	oid, err := preservedCommit(candidate, run, w, parent.Revision)
	if err != nil {
		return nil, err
	}
	objects := []string{oid}
	steps, err := tx.ReadSteps(ctx, run.ID, parent.Revision)
	if err != nil {
		return nil, err
	}
	if len(steps) != len(parent.Plan.Steps) {
		return nil, domain.ErrConflict
	}
	for i, previous := range steps {
		if previous.Ordinal != i || !reflect.DeepEqual(previous.Spec, parent.Plan.Steps[i]) {
			return nil, domain.ErrConflict
		}
		if !previous.Spec.Mutable || previous.Status != domain.StepAccepted {
			continue
		}
		if previous.Spec.WorkspaceID != w.ID {
			return nil, domain.ErrConflict
		}
		accepted, err := tx.ReadCandidate(ctx, previous.ID)
		if err != nil {
			return nil, err
		}
		oid, err := preservedCommit(accepted, run, w, parent.Revision)
		if err != nil {
			return nil, err
		}
		objects = append(objects, oid)
	}
	return objects, nil
}

func preservedCommit(candidate domain.Candidate, run domain.Run, w domain.Workspace, revision int64) (string, error) {
	if candidate.PlanRevision != revision || candidate.Generation != w.Generation || !candidate.Target.Valid() || candidate.Target.Kind != domain.TargetCommit || candidate.Target.Commit.RepoID != run.Request.RepoID {
		return "", domain.ErrConflict
	}
	return candidate.Target.Commit.OID, nil
}
