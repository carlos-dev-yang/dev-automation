package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func artifactCheckRequest(ctx context.Context, tx ports.StateTx, b domain.EvaluationBatch, spec domain.CheckSpec, effect domain.Effect) (domain.CheckExecution, error) {
	var empty domain.CheckExecution
	var recovery checkRecovery
	if err := domain.DecodeStrict([]byte(effect.Payload), &recovery); err != nil {
		return empty, err
	}
	if recovery.BatchID != b.ID || recovery.CheckID != spec.ID || recovery.Handle != (domain.ExecutionHandle{}) {
		return empty, domain.ErrConflict
	}
	plan, err := tx.ReadPlan(ctx, b.RunID, b.PlanRevision)
	if err != nil {
		return empty, err
	}
	boundary := plan.Plan.BlueprintBoundary
	if plan.Plan.Workflow != "dev-feature" || plan.Plan.ContractHash != b.ContractHash || boundary == nil || !boundary.Valid() || boundary.RunID != b.RunID || boundary.PlanRevision != b.PlanRevision || !b.Target.Valid() {
		return empty, domain.ErrConflict
	}
	body, err := tx.ReadArtifact(ctx, b.Target.Artifact.ID)
	if err != nil {
		return empty, err
	}
	if body.Hash != b.Target.Artifact.ContentHash {
		return empty, domain.ErrEvidenceUnavailable
	}
	return domain.CheckExecution{BatchID: b.ID, OperationKey: string(effect.ID), Spec: spec, Target: b.Target, Blueprint: &domain.BlueprintCheckInput{Body: body, Boundary: *boundary}}, nil
}
