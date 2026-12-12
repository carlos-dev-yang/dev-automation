package planning

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Evaluators receive public submission evidence, never another role's private
// session or draft assessment. Successful check logs remain referenced once;
// their trusted target-bound verdicts are not duplicated into every prompt.
func (c *Compiler) acceptanceSummary(ctx context.Context, scope domain.InputScope) (*contextassembly.Summary, error) {
	b, candidate := scope.Batch, scope.Candidate
	if b == nil || candidate == nil || candidate.StepID != scope.Step.ID || candidate.PlanRevision != scope.Run.PlanRevision || candidate.Generation != scope.Generation || !candidate.Target.Equal(b.Target) {
		return nil, domain.ErrConflict
	}
	result, complete := b.CheckOutcome()
	if b.Status != "checks" || !complete || result.Result != domain.Pass || b.SourceChanged {
		return nil, domain.ErrConflict
	}
	task, err := c.developmentTask(ctx, scope)
	if err != nil {
		return nil, err
	}
	summary := struct {
		Original        string                           `json:"original"`
		Corrections     []domain.Correction              `json:"corrections,omitempty"`
		Improvement     *domain.ImprovementAuthorization `json:"improvement,omitempty"`
		DevelopmentTask *developmentTask                 `json:"development_task,omitempty"`
		PlanningContext *domain.PlanningContext          `json:"planning_context,omitempty"`
		Candidate       domain.Candidate                 `json:"candidate"`
		Checks          []domain.CheckResult             `json:"checks"`
		Evidence        []verificationEvidence           `json:"evidence"`
	}{Original: scope.Run.Request.Text, Corrections: scope.Corrections, Improvement: scope.Run.Improvement, DevelopmentTask: task, PlanningContext: scope.PlanningContext, Candidate: *candidate, Checks: b.CheckResults, Evidence: []verificationEvidence{}}
	refs := []domain.ArtifactRef{candidate.Manifest, candidate.Report}
	if scope.PlanningContext != nil {
		refs = append(refs, scope.PlanningContext.Body)
	}
	if candidate.Target.Kind == domain.TargetArtifact {
		if scope.TargetBody == nil || scope.TargetBody.ID != candidate.Target.Artifact.ID || scope.TargetBody.Hash != candidate.Target.Artifact.ContentHash {
			return nil, domain.ErrConflict
		}
		refs = append(refs, *scope.TargetBody)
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
		summary.Evidence = append(summary.Evidence, verificationEvidence{Ref: ref, Text: string(raw)})
	}
	for _, check := range b.CheckResults {
		if err := c.store.Verify(ctx, check.Output); err != nil {
			return nil, err
		}
	}
	raw, err := domain.EncodeStrict(summary)
	if err != nil {
		return nil, err
	}
	ref, err := c.saveBytes(ctx, raw)
	if err != nil {
		return nil, err
	}
	return &contextassembly.Summary{Kind: "acceptance", Ref: ref, Text: raw}, nil
}
