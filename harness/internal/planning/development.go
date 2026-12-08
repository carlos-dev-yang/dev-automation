package planning

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"reflect"
	"slices"
)

func developmentBoundary(id domain.RunID, revision int64, paths []string, w domain.WorkflowSettings) *domain.BlueprintBoundary {
	return &domain.BlueprintBoundary{RunID: id, PlanRevision: revision, Paths: slices.Clone(paths), Checks: slices.Clone(w.Development.Checks), MaxRecoveryAttempts: w.Development.MaxRecoveryAttempts}
}
func (c *Compiler) supportedChecks(checks []domain.CheckSpec) error {
	for _, check := range checks {
		if c.checkCommands != nil && !c.checkCommands[check.Command] {
			return domain.ErrUnsupported
		}
	}
	return nil
}

type planningTask struct {
	Instructions   string                   `json:"instructions"`
	Boundary       domain.BlueprintBoundary `json:"boundary"`
	ArtifactSchema string                   `json:"artifact_schema"`
}

func (c *Compiler) planningTask(scope domain.InputScope) (*planningTask, error) {
	if scope.Plan.Workflow != "dev-feature" || scope.Step.Spec.Kind != domain.StepPlan {
		return nil, nil
	}
	if scope.Plan.Phase != "planning" || scope.Plan.BlueprintBoundary == nil {
		return nil, domain.ErrConflict
	}
	kind := scope.Step.Spec.Name + "-v1"
	schema, err := domain.PlanningArtifactSchema(kind)
	if err != nil {
		return nil, err
	}
	return &planningTask{Instructions: "Return a proposed JSON object matching artifact_schema inside plan-v1 artifact.content. Use exactly the supplied Run/revision and approved boundary. Do not declare approval. Use needs_decision for unresolved requirements.", Boundary: *scope.Plan.BlueprintBoundary, ArtifactSchema: string(schema)}, nil
}
func (p planSnapshot) phaseSteps(run domain.Run, w domain.WorkflowSettings) ([]domain.WorkflowStep, error) {
	if p.Workflow != "dev-feature" {
		if p.Phase != "" || p.BlueprintBoundary != nil {
			return nil, domain.ErrConflict
		}
		return w.Steps, nil
	}
	if p.Phase != "planning" {
		return nil, domain.ErrUnsupported
	}
	expected := developmentBoundary(run.ID, run.PlanRevision, p.Assessment.Paths, w)
	if !reflect.DeepEqual(expected, p.BlueprintBoundary) {
		return nil, domain.ErrConflict
	}
	return w.Steps[:3], nil
}
