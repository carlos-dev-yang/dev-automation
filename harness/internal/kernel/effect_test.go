package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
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
	after.Checks[0].DefinitionHash = "other"
	if checkEffect(before, after, "rule") != "" {
		t.Fatal("different check credited")
	}
}
