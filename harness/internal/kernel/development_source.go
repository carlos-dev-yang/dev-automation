package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
)

type developmentState struct {
	ClosedStarts terminalSnapshot
	Run          domain.Run
	Parent       domain.Plan
	Source       domain.DevelopmentSource
	Gate         domain.EvaluationBatch
	Workspace    domain.Workspace
	Refs         []domain.ArtifactRef
}

func readDevelopmentState(ctx context.Context, tx ports.StateTx, id domain.RunID) (developmentState, error) {
	var x developmentState
	var err error
	x.Run, err = tx.ReadRun(ctx, id)
	if err != nil {
		return x, err
	}
	if (x.Run.Status != domain.RunActive && (x.Run.Status != domain.RunWaiting || x.Run.WaitReason != "approval")) || x.Run.CancelRequested {
		return x, domain.ErrConflict
	}
	parent, err := tx.ReadPlan(ctx, id, x.Run.PlanRevision)
	if err != nil {
		return x, err
	}
	x.Parent = parent.Plan
	if x.Parent.Workflow != "dev-feature" || x.Parent.Phase != "planning" || !x.Parent.Snapshot.Valid() {
		return x, domain.ErrConflict
	}
	steps, err := tx.ReadSteps(ctx, id, x.Run.PlanRevision)
	if err != nil {
		return x, err
	}
	if len(x.Parent.Steps) != 3 || len(steps) != 3 || steps[0].Spec.Kind != domain.StepPlan || steps[1].Spec.Kind != domain.StepPlan || steps[2].Spec.Kind != domain.StepGate {
		return x, domain.ErrConflict
	}
	for i, step := range steps {
		if step.Status != domain.StepAccepted || !reflect.DeepEqual(step.Spec, x.Parent.Steps[i]) {
			return x, domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, step.ID)
		if err != nil {
			return x, err
		}
		if err := acceptedProgressBatch(ctx, tx, step, candidate, x.Parent); err != nil {
			return x, err
		}
		batch, err := tx.ReadBatch(ctx, step.CurrentBatchID)
		if err != nil {
			return x, err
		}
		if batch.SourceChanged {
			return x, domain.ErrConflict
		}
		if err := batchQuiescent(ctx, tx, batch); err != nil {
			return x, err
		}
		x.Refs = append(x.Refs, candidate.Manifest, candidate.Report)
		for _, check := range batch.CheckResults {
			x.Refs = append(x.Refs, check.Output)
		}
		for _, member := range batch.Members {
			x.Refs = append(x.Refs, member.Report)
		}
	}
	if err := x.collectSource(ctx, tx, steps[2]); err != nil {
		return x, err
	}
	x.ClosedStarts, err = developmentQuiescent(ctx, tx, id)
	if err != nil {
		return x, err
	}
	return x, nil
}
func (x *developmentState) collectSource(ctx context.Context, tx ports.StateTx, gate domain.Step) error {
	var err error
	x.Gate, err = tx.ReadBatch(ctx, gate.CurrentBatchID)
	if err != nil {
		return err
	}
	candidate, err := tx.ReadCandidate(ctx, gate.ID)
	if err != nil {
		return err
	}
	if err := evaluatorCandidateSource(ctx, tx, gate, candidate); err != nil {
		return err
	}
	if candidate.Target.Kind != domain.TargetArtifact {
		return domain.ErrConflict
	}
	frame, err := gatePlanningContext(ctx, tx, domain.InputScope{Step: gate, Plan: x.Parent})
	if err != nil {
		return err
	}
	if frame == nil || !frame.Equal(x.Gate.PlanningContext) {
		return domain.ErrConflict
	}
	body, err := tx.ReadArtifact(ctx, candidate.Target.Artifact.ID)
	if err != nil {
		return err
	}
	x.Source = domain.DevelopmentSource{PlanningSnapshot: x.Parent.Snapshot, Frame: *frame, Blueprint: domain.PlanningContext{Candidate: candidate, Body: body}, GateBatchID: x.Gate.ID, GateBatchVersion: x.Gate.Version}
	if !x.Source.Valid(x.Run.PlanRevision) {
		return domain.ErrConflict
	}
	x.Refs = append(x.Refs, x.Parent.Snapshot, frame.Body, body)
	x.Workspace, err = tx.ReadWorkspace(ctx, gate.Spec.WorkspaceID)
	if err != nil {
		return err
	}
	if x.Workspace.Mode != "run_worktree" || x.Workspace.CreatedForRunID != x.Run.ID || x.Workspace.OwnerRunID != x.Run.ID || x.Workspace.Reservation != "held" || x.Workspace.Lifecycle != "active" || x.Workspace.Generation != candidate.Generation {
		return domain.ErrConflict
	}

	return nil
}

func developmentQuiescent(ctx context.Context, tx ports.StateTx, id domain.RunID) (terminalSnapshot, error) {
	var proof terminalSnapshot
	attempts, err := tx.Attempts(ctx, id)
	if err != nil {
		return proof, err
	}
	closed := map[domain.AttemptID]domain.Attempt{}
	for _, a := range attempts {
		if a.Status != domain.AttemptExited || !a.CleanupComplete {
			return proof, domain.ErrConflict
		}
		closed[a.ID] = a
	}
	effects, err := tx.EffectsForRun(ctx, id)
	if err != nil {
		return proof, err
	}
	for _, effect := range effects {
		if effect.State == "pending" {
			return proof, domain.ErrConflict
		}
		if effect.State != "executing" && effect.State != "unknown" {
			continue
		}
		a, exists := closed[effect.AttemptID]
		if effect.Kind != "start_attempt" || !exists || a.RunID != id {
			return proof, domain.ErrConflict
		}
		proof.attempts = append(proof.attempts, a)
	}
	// Reuse the terminal/cleanup proof rules, without performing a terminal transition.
	if err := proof.collectAttemptEvidence(ctx, tx); err != nil {
		return proof, err
	}
	return proof, nil
}
