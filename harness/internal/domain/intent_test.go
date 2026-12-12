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
