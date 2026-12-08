package workflow_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func developmentBlueprint() (domain.Blueprint, workflow.BlueprintBoundary) {
	b := domain.Blueprint{SchemaVersion: "blueprint-v1", RunID: "run", PlanRevision: 1, Goals: []string{"deliver observed feature"}, NonGoals: []string{"replace unrelated subsystem"}, FullChecks: []string{"full"}, FinalReviewScope: []string{"VR-1", "VR-2", "VR-3", "VR-4"}, UnresolvedDecisions: []string{}, RecoveryAttempts: 1, CheckpointGroups: []domain.BlueprintCheckpoint{}}
	for _, id := range []string{"a", "b", "c", "d"} {
		vr := "VR-" + map[string]string{"a": "1", "b": "2", "c": "3", "d": "4"}[id]
		b.AcceptanceRequirements = append(b.AcceptanceRequirements, domain.BlueprintRequirement{ID: vr, Expectation: "observable outcome for " + id, EvidenceKind: "check"})
		b.Slices = append(b.Slices, domain.BlueprintSlice{ID: id, Goal: "implement " + id, Paths: []string{id + ".go"}, DependsOn: []string{}, VRIDs: []string{vr}, FastChecks: []string{"fast"}, DoneConditions: []domain.BlueprintCondition{{VRID: vr, Expectation: "assert outcome for " + id, Checks: []string{"fast"}}}})
	}
	b.Slices[1].DependsOn = []string{"a"}
	b.Slices[2].DependsOn = []string{"b"}
	// A separate slice may edit the same file: path overlap is not a dependency.
	b.Slices[3].Paths = []string{"b.go"}
	b.Slices[1].CheckpointAfter = "area"
	b.CheckpointGroups = []domain.BlueprintCheckpoint{{ID: "area", SliceIDs: []string{"a", "b"}, Checks: []string{"area"}, RecoveryScope: []string{"a", "b"}}}
	boundary := workflow.BlueprintBoundary{RunID: "run", PlanRevision: 1, Paths: []string{"a.go", "b.go", "c.go"}, MaxRecoveryAttempts: 1, Checks: []domain.CheckSpec{}}
	for _, id := range []string{"fast", "area", "full"} {
		boundary.Checks = append(boundary.Checks, domain.CheckSpec{ID: id, Version: "1", Command: "go", DefinitionHash: "approved-" + id, TimeoutMillis: 1000, Required: true})
	}
	return b, boundary
}

func TestBlueprintKeepsStableSliceOrderAndLocalFailureBoundary(t *testing.T) {
	b, boundary := developmentBlueprint()
	layout, err := workflow.ValidateBlueprint(b, boundary)
	if err != nil || !slices.Equal(layout.SliceOrder, []string{"a", "b", "c", "d"}) {
		t.Fatal(layout, err)
	}
	slices.Reverse(b.Slices)
	again, err := workflow.ValidateBlueprint(b, boundary)
	if err != nil || !reflect.DeepEqual(layout, again) {
		t.Fatal("storage order changed schedule", again, err)
	}
	affected, err := workflow.AffectedSlices(b, []string{"b"})
	if err != nil || !slices.Equal(affected, []string{"b", "c"}) {
		t.Fatal("lost earlier/unrelated progress or descendant invalidation", affected, err)
	}
	if _, err := workflow.AffectedSlices(b, []string{"missing"}); err == nil {
		t.Fatal("unknown recovery root silently ignored")
	}
}

func TestBlueprintRejectsInvalidCoverageAuthorityAndUnboundedRecovery(t *testing.T) {
	cases := map[string]func(*domain.Blueprint, *workflow.BlueprintBoundary){
		"optional condition evidence":  func(_ *domain.Blueprint, boundary *workflow.BlueprintBoundary) { boundary.Checks[0].Required = false },
		"optional checkpoint evidence": func(_ *domain.Blueprint, boundary *workflow.BlueprintBoundary) { boundary.Checks[1].Required = false },
		"cycle":                        func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.Slices[0].DependsOn = []string{"c"} },
		"missing dependency":           func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.Slices[1].DependsOn = []string{"missing"} },
		"duplicate ID":                 func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.Slices[1].ID = "a" },
		"missing VR":                   func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.Slices[0].VRIDs = []string{"unknown"} },
		"uncovered VR": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) {
			b.AcceptanceRequirements = append(b.AcceptanceRequirements, domain.BlueprintRequirement{ID: "VR-5", Expectation: "required outcome", EvidenceKind: "review"})
			b.FinalReviewScope = append(b.FinalReviewScope, "VR-5")
		},
		"missing final coverage": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.FinalReviewScope = b.FinalReviewScope[:3] },
		"unknown check": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) {
			b.Slices[0].FastChecks = []string{"arbitrary-shell"}
		},
		"no observable condition": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) {
			b.Slices[0].DoneConditions[0].Checks = []string{}
		},
		"undeclared condition evidence": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) {
			b.Slices[0].DoneConditions[0].Checks = []string{"area"}
		},
		"scope escape": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.Slices[0].Paths = []string{"outside.go"} },
		"traversal":    func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.Slices[0].Paths = []string{"../a.go"} },
		"wrong Run":    func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.RunID = "other" },
		"stale plan":   func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.PlanRevision = 2 },
		"unresolved decision": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) {
			b.UnresolvedDecisions = []string{"which API?"}
		},
		"unbounded recovery": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.RecoveryAttempts = 100 },
		"missing full":       func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) { b.FullChecks = nil },
		"premature checkpoint": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) {
			b.Slices[0].CheckpointAfter = "area"
			b.Slices[1].CheckpointAfter = ""
		},
		"foreign recovery scope": func(b *domain.Blueprint, _ *workflow.BlueprintBoundary) {
			b.CheckpointGroups[0].RecoveryScope = []string{"missing"}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			b, boundary := developmentBlueprint()
			change(&b, &boundary)
			if _, err := workflow.ValidateBlueprint(b, boundary); err == nil {
				t.Fatal("invalid blueprint accepted")
			}
		})
	}
}

func TestBlueprintReviewConditionsDoNotForcePerSliceFullChecks(t *testing.T) {
	b, boundary := developmentBlueprint()
	b.AcceptanceRequirements[3].EvidenceKind = "review"
	b.Slices[3].FastChecks = []string{}
	b.Slices[3].DoneConditions[0].Checks = []string{}
	raw, err := domain.EncodeStrict(b)
	if err != nil {
		t.Fatal(err)
	}
	parsed, layout, err := workflow.ParseBlueprint(raw, boundary)
	if err != nil || len(parsed.Slices[3].FastChecks) != 0 || !slices.Equal(layout.SliceOrder, []string{"a", "b", "c", "d"}) {
		t.Fatal(parsed, layout, err)
	}
	// A planner cannot grant its own approval or add executable configuration.
	forged := append(slices.Clone(raw[:len(raw)-1]), []byte(`,"approved":true}`)...)
	if _, _, err := workflow.ParseBlueprint(forged, boundary); err == nil {
		t.Fatal("planner supplied approval field")
	}
}

func TestBlueprintKeepsOptionalDiagnosticsOutsideCompletionConditions(t *testing.T) {
	b, boundary := developmentBlueprint()
	diagnostic := boundary.Checks[0]
	diagnostic.ID = "diagnostic"
	diagnostic.Required = false
	boundary.Checks = append(boundary.Checks, diagnostic)
	b.Slices[0].FastChecks = append(b.Slices[0].FastChecks, "diagnostic")
	b.CheckpointGroups[0].Checks = append(b.CheckpointGroups[0].Checks, "diagnostic")
	if _, err := workflow.ValidateBlueprint(b, boundary); err != nil {
		t.Fatal("optional diagnostic was mistaken for completion evidence", err)
	}
}
