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
	summary := struct {
		Candidate domain.Candidate       `json:"candidate"`
		Checks    []domain.CheckResult   `json:"checks"`
		Evidence  []verificationEvidence `json:"evidence"`
	}{Candidate: *candidate, Checks: b.CheckResults, Evidence: []verificationEvidence{}}
	for _, ref := range []domain.ArtifactRef{candidate.Manifest, candidate.Report} {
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
