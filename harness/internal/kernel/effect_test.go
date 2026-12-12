package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
	"testing"
)

func TestDecisionEffectRequiresComparableCheck(t *testing.T) {
	target := domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "pin"}}
	hash := domain.Digest([]byte("test"))
	before := domain.EvaluationBatch{Status: "finished", Target: target, Checks: []domain.CheckSpec{{ID: "rule", DefinitionHash: "a"}}, CheckResults: []domain.CheckResult{{ID: "rule", DefinitionHash: "a", Target: target, Output: domain.ArtifactRef{ID: "sha256:" + hash, Hash: hash, Size: 4}, Verdict: domain.Fail}}, Result: domain.EvaluationResult{Result: domain.Pass}}
	after := before
	after.Checks = []domain.CheckSpec{{ID: "rule", DefinitionHash: "a", Required: true}}
	after.Result.Result = domain.Fail
	if checkEffect(before, after, "rule") == "" {
		t.Fatal("policy change lost")
	}
	for _, verdict := range []domain.Verdict{domain.Fail, domain.Error, domain.Inconclusive, ""} {
		a, b := before, after
		other := domain.CheckSpec{ID: "other", DefinitionHash: "b", Required: true}
		a.Checks = append(slices.Clone(a.Checks), other)
		b.Checks = append(slices.Clone(b.Checks), other)
		r := before.CheckResults[0]
		r.ID, r.DefinitionHash, r.Verdict = "other", "b", domain.Pass
		a.CheckResults = append(slices.Clone(a.CheckResults), r)
		if verdict != "" {
			r.Verdict = verdict
			b.CheckResults = append(slices.Clone(b.CheckResults), r)
		}
		if checkEffect(a, b, "rule") != "" {
			t.Errorf("credited with another required result %q", verdict)
		}
	}
	after.Checks[0].DefinitionHash = "other"
	if checkEffect(before, after, "rule") != "" {
		t.Fatal("different check credited")
	}
}

type effectEvidence struct{ ports.EvidenceStore }

func (effectEvidence) Verify(_ context.Context, ref domain.ArtifactRef) error {
	if ref.ID == "missing" {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
func TestDecisionEffectRequiresReadableOutputs(t *testing.T) {
	s := Service{evidence: effectEvidence{}}
	batch := func(id string) domain.EvaluationBatch {
		return domain.EvaluationBatch{CheckResults: []domain.CheckResult{{Output: domain.ArtifactRef{ID: id}}}}
	}
	a, b := batch("present"), batch("missing")
	if !s.availableOutputs(t.Context(), a, a) || s.availableOutputs(t.Context(), a, b) || s.availableOutputs(t.Context(), b, a) {
		t.Fatal("comparison must verify both outputs")
	}
}
