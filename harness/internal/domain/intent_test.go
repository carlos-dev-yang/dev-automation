package domain

import "testing"

func TestIntentReview(t *testing.T) {
	c := EvaluationContract{Target: Target{Kind: TargetCommit, Commit: &CommitTarget{RepoID: "r", OID: "oid"}}, ContractHash: "pin", Roles: []string{"reviewer-b"}, Requirements: []string{"design", "intent"}}
	report := Report{Role: "reviewer-b", Target: c.Target, ContractHash: c.ContractHash, Result: Pass, Coverage: Coverage{Reviewed: []string{"design"}, Unreviewed: []string{}}, Findings: []Finding{}, EvidenceRefs: []string{"source"}}
	evaluate := func() Verdict { return Evaluate(c, []Report{report}, map[string]bool{"source": true}).Result }
	if evaluate() != Inconclusive {
		t.Fatal("summary only")
	}
	report.Coverage.Reviewed = append(report.Coverage.Reviewed, "intent")
	report.Findings = []Finding{{Severity: Medium, Message: "design omitted explicit user prohibition", Cause: "design"}}
	if evaluate() != Fail {
		t.Fatal("confirmed mismatch accepted")
	}
}
func TestIntentEvidence(t *testing.T) {
	target := Target{Kind: TargetCommit, Commit: &CommitTarget{RepoID: "r", OID: "oid"}}
	report := Report{Role: "reviewer-b", Target: target, ContractHash: "pin", Result: Pass, Coverage: Coverage{Reviewed: []string{IntentReview}, Unreviewed: []string{}}, Findings: []Finding{}, EvidenceRefs: []string{"different-run"}}
	c := EvaluationContract{Target: target, ContractHash: "pin", Roles: []string{report.Role}, Requirements: report.Coverage.Reviewed, CandidateEvidence: "current-manifest"}
	if Evaluate(c, []Report{report}, map[string]bool{"different-run": true}).Result != Inconclusive {
		t.Fatal("foreign evidence credited")
	}
}
func TestManifestAloneCannotProveBehavior(t *testing.T) {
	target := Target{Kind: TargetCommit, Commit: &CommitTarget{RepoID: "repo", OID: "oid"}}
	reqs := []string{IntentReview, FalseSuccess}
	c := EvaluationContract{CandidateEvidence: "manifest", Target: target, ContractHash: "hash", Roles: []string{"a", "b"}, Requirements: reqs}
	var reports []Report
	for _, role := range c.Roles {
		reports = append(reports, Report{Role: role, Target: target, ContractHash: "hash", Result: Pass, Coverage: Coverage{Reviewed: reqs, Unreviewed: []string{}}, EvidenceRefs: []string{"manifest"}, Findings: []Finding{}})
	}
	if got := Evaluate(c, reports, map[string]bool{"manifest": true}); got.Result != Inconclusive {
		t.Fatal(got)
	}

	basis := &ObservationBasis{Batch: "b", Producer: "writer", Original: "original", Answers: []string{"only trash"}}
	c.Basis = basis
	evidence := map[string]bool{"manifest": true}
	for _, id := range BehaviorChecks() {
		hash := Digest([]byte(id))
		ref := ArtifactRef{ID: "sha256:" + hash, Hash: hash, Size: int64(len(id))}
		basis.Checks = append(basis.Checks, CheckSpec{ID: id, Required: true, DefinitionHash: hash})
		basis.Results = append(basis.Results, CheckResult{ID: id, Verdict: Pass, Output: ref, Target: target, DefinitionHash: hash})
		evidence[ref.ID] = true
	}
	for i := range reports {
		ref := basis.Results[i].Output.ID
		reports[i].EvidenceRefs = append(reports[i].EvidenceRefs, ref)
		reports[i].Comparison = &IntentComparison{Batch: "b", Producer: "writer", Original: "original", Answers: basis.Answers, Observed: ref, Assessment: "Confirmed transfer to trash."}
	}
	if got := Evaluate(c, reports, evidence); got.Result != Pass {
		t.Fatal(got)
	}
	basis.Answers = []string{"only trash", "exclude protected files"}
	for i := range reports {
		reports[i].Comparison.Answers = basis.Answers
	}
	if got := Evaluate(c, reports, evidence); got.Result != Pass {
		t.Fatal("ordered corrections", got)
	}
	for i := range reports {
		for _, stale := range [][]string{nil, basis.Answers[:1], {"exclude protected files", "only trash"}, {"only trash", "only trash"}} {
			reports[i].Comparison.Answers = stale
			if got := Evaluate(c, reports, evidence); got.Result != Inconclusive {
				t.Fatal("stale answer", i, stale, got)
			}
		}
		reports[i].Comparison.Answers = basis.Answers
	}
	basis.Results = basis.Results[:2]
	if got := Evaluate(c, reports, evidence); got.Result != Inconclusive {
		t.Fatal("no exception", got)
	}
}
