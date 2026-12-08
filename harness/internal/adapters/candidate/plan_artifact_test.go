package candidate_test

import (
	"context"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

// Bind a trusted test plan input independently of automatic workflow routing.
// This tests collection, not dev-feature admission or plan approval.
func planArtifactFixture(t *testing.T, goals ...domain.CompletionGoal) (*evidencefs.Store, domain.CandidateCapture) {
	t.Helper()
	fs, r := fixture(t, true, goals...)
	ctx := context.Background()
	loaded, err := contextassembly.LoadStored(ctx, fs, r.Input)
	if err != nil {
		t.Fatal(err)
	}
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(loaded.Contract, &contract); err != nil {
		t.Fatal(err)
	}
	contract.Workflow = "dev-feature"
	for i := range contract.Roles {
		if contract.Roles[i].Role == r.Attempt.Role {
			contract.Roles[i].Mode = "plan"
			contract.Roles[i].ReportSchema = "plan-v1"
		}
	}
	bundle, err := skillset.LoadBundle(ctx, fs, loaded.Manifest.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.Read(ctx, contract.Input)
	if err != nil {
		t.Fatal(err)
	}
	p := loaded.Manifest.Requested
	input := contextassembly.Request{Binding: loaded.Manifest.Binding, Contract: contract, Bundle: bundle, Role: p.Role, Input: raw, Capability: domain.ExecutorCapability{Adapter: p.Adapter, Version: loaded.Manifest.AdapterVersion, Models: []string{p.Model}, Efforts: []string{p.Effort}, ReportSchemas: []string{"plan-v1"}, FreshSession: true}}
	r.Input, err = contextassembly.Persist(ctx, fs, input)
	if err != nil {
		t.Fatal(err)
	}
	r.Plan.Workflow = "dev-feature"
	r.Step.Spec.Kind = domain.StepPlan
	r.Step.Spec.Mutable = false
	r.Attempt.Mutable = false
	r.Attempt.InputRef = r.Input.ID
	return fs, r
}
func TestPlanArtifactFrozenWithoutClaimingBlueprintAcceptance(t *testing.T) {
	for _, mode := range []string{"clean", "synced", "pr_ready", "merged", "invalid_blueprint_schema", "dirty", "producer_changed_source", "source_moved_during_capture", "wrong_owner", "missing_body", "wrong_format"} {
		t.Run(mode, func(t *testing.T) {
			goal := domain.GoalValidated
			if mode == "synced" || mode == "pr_ready" || mode == "merged" {
				goal = domain.CompletionGoal(mode)
			}
			fs, r := planArtifactFixture(t, goal)
			content := `{"schema_version":"blueprint-v1","goals":["fixture only"]}`
			if mode == "invalid_blueprint_schema" {
				content = `{"not_a_blueprint":true}`
			}
			report := domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "proposed plan", ProgressRef: "proposal", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "json", Content: content}}
			if mode == "missing_body" {
				report.Artifact = nil
			}
			if mode == "wrong_format" {
				report.Artifact.Format = "markdown"
			}
			r.Report = save(t, fs, report)
			r.Attempt.OutputRef = r.Report.ID
			source := &observedSource{dirty: mode == "dirty", move: mode == "source_moved_during_capture"}
			if mode == "producer_changed_source" {
				r.Attempt.Dirty = true
			}
			if mode == "wrong_owner" {
				r.Resource.OwnerRunID = "foreign"
			}
			result, err := candidate.New(fs, source, nil).Capture(context.Background(), r)
			switch mode {
			case "clean", "synced", "pr_ready", "merged", "invalid_blueprint_schema":
				if err != nil || !result.OwnershipKnown || result.Target.Kind != domain.TargetArtifact || !result.Body.Valid() || !result.Manifest.Valid() {
					t.Fatalf("plan not frozen: %+v %v", result, err)
				}
				body, err := fs.Read(context.Background(), result.Body)
				if err != nil || string(body) != content {
					t.Fatal("body changed", string(body), err)
				}
				// Collection preserves invalid proposals for the gate; it grants no PASS.
			case "dirty", "producer_changed_source":
				if err != nil || !result.Dirty || result.Target.Valid() {
					t.Fatalf("source modification hidden: %+v %v", result, err)
				}
			case "source_moved_during_capture", "wrong_owner":
				if err == nil {
					t.Fatal("unowned or moving planning source accepted")
				}
			case "missing_body", "wrong_format":
				if err != nil || result.Target.Valid() || result.Report.Valid() {
					t.Fatalf("incomplete artifact accepted: %+v %v", result, err)
				}
			}
		})
	}
}
