package planning

import (
	"context"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

type developmentRepairTask struct {
	Instructions   string                  `json:"instructions"`
	Failure        domain.GateFailure      `json:"failure"`
	RepairSlices   []domain.BlueprintSlice `json:"repair_slices"`
	PreserveSlices []domain.BlueprintSlice `json:"preserve_slices"`
	Evidence       []verificationEvidence  `json:"evidence"`
}

func (c *Compiler) developmentRepairTask(ctx context.Context, scope domain.InputScope, b domain.Blueprint) (*developmentRepairTask, error) {
	r := scope.Plan.Recovery
	_, w, err := c.loadPlan(ctx, scope.Run, scope.Plan)
	if err != nil {
		return nil, err
	}
	layout, err := workflow.ExpandDevelopmentRecoveryThrough(b, *scope.Plan.BlueprintBoundary, w, r.OriginStep, r.ExecutedThrough)
	if err != nil {
		return nil, err
	}
	task := &developmentRepairTask{Instructions: "Repair the fixed failed candidate with a new commit. The failed baseline is not accepted progress. Preserve unrelated behavior and existing changes, including shared files. Do not reset, force push, or restore entire paths. Do not implement future slices. Use the listed conditions and failure evidence; request a decision if safe repair needs broader authority.", Failure: r.Failure, RepairSlices: []domain.BlueprintSlice{}, PreserveSlices: []domain.BlueprintSlice{}, Evidence: []verificationEvidence{}}
	byID := map[string]domain.BlueprintSlice{}
	for _, slice := range b.Slices {
		byID[slice.ID] = slice
	}
	for _, id := range layout.RepairSlices {
		task.RepairSlices = append(task.RepairSlices, byID[id])
	}
	for _, id := range layout.PreservedSlices {
		task.PreserveSlices = append(task.PreserveSlices, byID[id])
	}
	refs := slices.Clone(r.Failure.Reports)
	for _, check := range r.Failure.Checks {
		if check.Verdict != domain.Pass {
			refs = append(refs, check.Output)
		}
	}
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref.ID] {
			continue
		}
		seen[ref.ID] = true
		raw, err := c.store.Read(ctx, ref)
		if err != nil {
			return nil, err
		}
		task.Evidence = append(task.Evidence, verificationEvidence{Ref: ref, Text: string(raw)})
	}
	return task, nil
}
