package contextassembly_test

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPlanningInputFreezesAcceptedBodyAndRejectsMissingOrForeignContext(t *testing.T) {
	ctx := context.Background()
	request, store, root := assemblyWithStore(t)
	request.Contract.Workflow = "dev-feature"
	request.Contract.Roles[0].Mode = "plan"
	request.Contract.Roles[0].ReportSchema = "plan-v1"
	request.Capability.ReportSchemas = []string{"plan-v1"}
	request.Binding = &domain.ExecutionBinding{RunID: "run", StepID: "blueprint", PlanRevision: 1, PlanHash: "approved-plan", WorkspaceID: "w", Generation: 1, Role: "writer", Purpose: "work"}
	raw := []byte(`{"schema_version":"frame-v1","goals":["preserve bounded retry"]}`)
	stage, err := store.Stage(ctx, bytes.NewReader(raw), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	body, err := store.Finalize(ctx, stage)
	if err != nil {
		t.Fatal(err)
	}
	public := domain.PlanningContext{Body: body, Candidate: domain.Candidate{StepID: "frame", AttemptID: "frame-worker", PlanRevision: 1, Generation: 1, Manifest: body, Report: body, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}}}}
	request.PlanningContext = &public
	ref, err := contextassembly.Persist(ctx, store, request)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.LoadStored(ctx, store, ref)
	if err != nil || !reflect.DeepEqual(loaded.Manifest.PlanningContext, &public) {
		t.Fatal(loaded.Manifest, err)
	}
	request.Contract.Roles[0].Mode = "evaluate"
	request.Contract.Roles[0].ReportSchema = "evaluation-v2"
	request.Capability.ReportSchemas = []string{"evaluation-v2"}
	request.Binding.Purpose = "evaluate"
	request.Binding.BatchID = "gate0-batch"
	request.Target = &public.Candidate.Target
	request.TargetBody = &body
	evalRef, err := contextassembly.Persist(ctx, store, request)
	if err != nil {
		t.Fatal("public Frame unavailable to independent evaluator", err)
	}
	evaluated, err := contextassembly.LoadStored(ctx, store, evalRef)
	if err != nil || evaluated.Manifest.TargetBody == nil || *evaluated.Manifest.TargetBody != body || !evaluated.Manifest.PlanningContext.Equal(&public) {
		t.Fatal(evaluated.Manifest, err)
	}
	foreign := public
	foreign.Candidate.PlanRevision = 2
	request.PlanningContext = &foreign
	if _, err := contextassembly.Persist(ctx, store, request); err == nil {
		t.Fatal("foreign revision context accepted")
	}
	if err := os.Remove(filepath.Join(root, "objects", body.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := contextassembly.LoadStored(ctx, store, ref); err == nil {
		t.Fatal("missing planning body ignored during input restore")
	}
}
