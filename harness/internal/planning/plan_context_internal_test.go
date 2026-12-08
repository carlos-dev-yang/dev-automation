package planning

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
	"testing"
)

func TestPlanContinuationContainsExactPublicArtifactBody(t *testing.T) {
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	body := []byte(`{"acceptance_criteria":["retry twice and stop on cancel"]}`)
	stage, err := fs.Stage(ctx, bytes.NewReader(body), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := fs.Finalize(ctx, stage)
	if err != nil {
		t.Fatal(err)
	}
	c := New(fs, nil)
	scope := domain.InputScope{Purpose: "work", PlanningContext: &domain.PlanningContext{Body: ref}}
	summary, err := c.continuation(ctx, scope)
	if err != nil || summary == nil {
		t.Fatal(summary, err)
	}
	var delivered continuation
	if err := domain.DecodeStrict(summary.Text, &delivered); err != nil {
		t.Fatal(err)
	}
	if delivered.PlanningBody != string(body) || delivered.PlanningContext.Body != ref || delivered.PreviousReport != "" {
		t.Fatal("lost public body or invented prior transcript", delivered)
	}
	if err := fs.Verify(ctx, summary.Ref); err != nil {
		t.Fatal(err)
	}
}

func TestGateAcceptanceSummaryContainsBothPublicPlanningBodies(t *testing.T) {
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	c := New(fs, nil)
	frame, err := c.saveBytes(ctx, []byte(`{"acceptance_criteria":["bounded retries from Frame"]}`))
	if err != nil {
		t.Fatal(err)
	}
	blueprint, err := c.saveBytes(ctx, []byte(`{"slices":["implementation proposed by Blueprint"]}`))
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := c.saveBytes(ctx, []byte(`{"public":"submission"}`))
	if err != nil {
		t.Fatal(err)
	}
	target := domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: blueprint.ID, ContentHash: blueprint.Hash}}
	scope := domain.InputScope{TargetBody: &blueprint, Purpose: "evaluate", Run: domain.Run{PlanRevision: 1}, Step: domain.Step{ID: "gate0"}, Generation: 1, Candidate: &domain.Candidate{StepID: "gate0", PlanRevision: 1, Generation: 1, Target: target, Manifest: envelope, Report: envelope}, Batch: &domain.EvaluationBatch{Status: "checks", Target: target}, PlanningContext: &domain.PlanningContext{Body: frame}}
	summary, err := c.continuation(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"bounded retries from Frame", "implementation proposed by Blueprint"} {
		if !strings.Contains(string(summary.Text), required) {
			t.Fatalf("missing public planning body %s: %s", required, summary.Text)
		}
	}
}
