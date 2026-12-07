package planning

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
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
