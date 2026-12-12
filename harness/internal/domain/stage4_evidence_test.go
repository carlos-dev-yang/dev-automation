package domain

import "testing"

func TestComparisonNeedsExplicitAnswersAndCurrentSource(t *testing.T) {
	target := Target{Kind: TargetArtifact, Artifact: &ArtifactTarget{ID: "body", ContentHash: "sha"}}
	req := []string{IntentReview}
	basis := &ObservationBasis{Batch: "batch", Producer: "writer", Original: "request"}
	c := EvaluationContract{Target: target, ContractHash: "plan", CandidateEvidence: "manifest", Roles: []string{"b"}, Requirements: req, Basis: basis}
	comparison := IntentComparison{Batch: "batch", Producer: "writer", Original: "request", Answers: []string{}, Observed: "body", Assessment: "compared requested text"}
	r := Report{SchemaVersion: "v2", Target: target, ContractHash: "plan", Role: "b", Result: Pass, Coverage: Coverage{Reviewed: req, Unreviewed: []string{}}, Findings: []Finding{}, EvidenceRefs: []string{"body", "manifest", "unrelated"}}
	for name, change := range map[string]func(*IntentComparison){"valid": func(*IntentComparison) {}, "missing answers": func(x *IntentComparison) { x.Answers = nil }, "other batch": func(x *IntentComparison) { x.Batch = "old" }, "wrong writer": func(x *IntentComparison) { x.Producer = "other" }, "foreign object": func(x *IntentComparison) { x.Observed = "unrelated" }} {
		t.Run(name, func(t *testing.T) {
			x := comparison
			change(&x)
			r.Comparison = &x
			want := Inconclusive
			if name == "valid" {
				want = Pass
			}
			got := Evaluate(c, []Report{r}, map[string]bool{"manifest": true, "body": true, "unrelated": true})
			if got.Result != want {
				t.Fatal(got)
			}
		})
	}
}
func TestWhitespaceIsNotAnAnswer(t *testing.T) {
	if (ArtifactDelivery{Format: "text", Content: " \n\t"}).Valid() {
		t.Fatal("empty delivery accepted")
	}
}
