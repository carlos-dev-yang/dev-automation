package planning

import (
	"context"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

type developmentTask struct {
	Recovery     *developmentRepairTask        `json:"recovery,omitempty"`
	Instructions string                        `json:"instructions"`
	Goals        []string                      `json:"goals"`
	NonGoals     []string                      `json:"non_goals"`
	Requirements []domain.BlueprintRequirement `json:"requirements"`
	Slice        *domain.BlueprintSlice        `json:"slice,omitempty"`
	Checkpoint   *domain.BlueprintCheckpoint   `json:"checkpoint,omitempty"`
}

func (c *Compiler) developmentTask(ctx context.Context, scope domain.InputScope) (*developmentTask, error) {
	if scope.Plan.Phase != "execution" {
		return nil, nil
	}
	if scope.Plan.Development == nil || scope.Plan.BlueprintBoundary == nil {
		return nil, domain.ErrConflict
	}
	raw, err := c.store.Read(ctx, scope.Plan.Development.Blueprint.Body)
	if err != nil {
		return nil, err
	}
	b, _, err := workflow.ParseBlueprint(raw, *scope.Plan.BlueprintBoundary)
	if err != nil {
		return nil, err
	}
	task := &developmentTask{Instructions: "Follow this fixed Blueprint scope and observable conditions. Preserve accepted progress. Ask for a decision before expanding the approved boundary. Intermediate acceptance does not replace final full checks and independent A/B.", Goals: b.Goals, NonGoals: b.NonGoals, Requirements: []domain.BlueprintRequirement{}}
	for _, slice := range b.Slices {
		if scope.Step.Spec.Name == "slice:"+slice.ID {
			task.Slice = &slice
		}
	}
	for _, group := range b.CheckpointGroups {
		if scope.Step.Spec.Name == "checkpoint:"+group.ID {
			task.Checkpoint = &group
		}
	}
	if task.Slice == nil && task.Checkpoint == nil && scope.Step.Spec.Name != "final" {
		if scope.Plan.Recovery == nil || scope.Step.Spec.Name != "recovery:"+scope.Plan.Recovery.OriginStep {
			return nil, domain.ErrConflict
		}
		task.Recovery, err = c.developmentRepairTask(ctx, scope, b)
		if err != nil {
			return nil, err
		}
	}
	for _, r := range b.AcceptanceRequirements {
		if slices.Contains(scope.Step.Spec.Requirements, r.ID) {
			task.Requirements = append(task.Requirements, r)
		}
	}
	return task, nil
}
