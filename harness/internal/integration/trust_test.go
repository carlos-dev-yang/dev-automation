package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
)

func TestTrustActivationRequiresAuthorityCASAndKeepsExistingRunPinned(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	snapshot := func(body string) domain.ArtifactRef {
		t.Helper()
		catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{"base/SKILL.md": {Data: []byte("---\nname: base\ndescription: base\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\n" + body)}}))
		if err != nil {
			t.Fatal(err)
		}
		ref, err := catalog.SaveSnapshot(ctx, fs)
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
	first := snapshot("first policy")
	second := snapshot("second policy")
	registerProject(t, store, "owner", "p", "r")
	svc := testService(store, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithTrustValidator(trust.New(fs)))
	activation := domain.ActivationRequest{Kind: "skills", Scope: "global", Snapshot: first, ApprovalRef: "human-review-1", Reason: "initial approved source"}
	if _, err := svc.ActivateTrustSource(ctx, "worker", activation); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("worker activated source: %v", err)
	}
	current, err := svc.ActivateTrustSource(ctx, "owner", activation)
	if err != nil || current.Generation != 1 {
		t.Fatalf("activation: %+v %v", current, err)
	}
	request := domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "pinned", ProjectID: "p", RepoID: "r", Text: "work", Goal: domain.GoalAnswer}
	run, err := svc.Submit(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	activation.Snapshot = second
	if _, err := svc.ActivateTrustSource(ctx, "owner", activation); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale activation overwrote pointer: %v", err)
	}
	activation.ExpectedGeneration = 1
	if _, err := svc.ActivateTrustSource(ctx, "owner", activation); err != nil {
		t.Fatal(err)
	}
	replay, err := svc.Submit(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if replay.ID != run.ID || len(replay.TrustSources) != 1 || replay.TrustSources[0].Snapshot != first {
		t.Fatalf("existing Run silently changed source: %+v", replay)
	}
	request.ExternalKey = "new"
	newer, err := svc.Submit(ctx, request)
	if err != nil || len(newer.TrustSources) != 1 || newer.TrustSources[0].Snapshot != second {
		t.Fatalf("new Run did not pin activation: %+v %v", newer, err)
	}
	activation.ExpectedGeneration = 2
	activation.Snapshot = evidence(t, fs, "not a skill manifest")
	if _, err := svc.ActivateTrustSource(ctx, "owner", activation); err == nil {
		t.Fatal("invalid snapshot activated")
	}
	kept, err := store.ReadActivation(ctx, "skills", "global")
	if err != nil || kept.Generation != 2 || kept.Snapshot != second {
		t.Fatalf("validation failure changed pointer: %+v %v", kept, err)
	}
	events, err := store.ActivationEvents(ctx, "skills", "global")
	if err != nil || len(events) != 2 || events[1].Actor != "owner" {
		t.Fatalf("activation audit lost: %+v %v", events, err)
	}
}

func TestEffectiveActivationRollsBackBothDirections(t *testing.T) {
	ctx := t.Context()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	svc, fs := chatService(t, state, &chatFixture{action: "answer"})
	activate := func(kind, scope string, ref domain.ArtifactRef, n int64) error {
		_, err := svc.ActivateTrustSource(ctx, "owner", domain.ActivationRequest{Kind: kind, Scope: scope, Snapshot: ref, ExpectedGeneration: n, ApprovalRef: "review", Reason: "fixture"})
		return err
	}
	snapshot := func(id string) domain.ArtifactRef {
		t.Helper()
		catalog, e := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{id + "/SKILL.md": {Data: []byte("---\nname: " + id + "\ndescription: base\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n  roles: [planner]\n---\npolicy")}}))
		if e != nil {
			t.Fatal(e)
		}
		ref, e := catalog.SaveSnapshot(ctx, fs)
		if e != nil {
			t.Fatal(e)
		}
		return ref
	}
	base := snapshot("base")
	if err := activate("skills", "global", base, 0); err != nil {
		t.Fatal(err)
	}
	if err := activate("skills", "global", snapshot("other"), 1); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatalf("missing base: %v", err)
	}
	prior, err := state.ReadActivation(ctx, "settings", "project")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.Read(ctx, prior.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var settings domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &settings); err != nil {
		t.Fatal(err)
	}
	settings.Workflows[1].Roles[2].ContextBudgetBytes = 1
	raw, err = domain.EncodeStrict(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := activate("settings", "project", evidence(t, fs, string(raw)), 1); !errors.Is(err, domain.ErrInputBudget) {
		t.Fatalf("reviewer budget: %v", err)
	}
	for _, tc := range []struct {
		kind, scope string
		want        domain.ArtifactRef
	}{{"skills", "global", base}, {"settings", "project", prior.Snapshot}} {
		got, e := state.ReadActivation(ctx, tc.kind, tc.scope)
		if e != nil || got.Generation != 1 || got.Snapshot != tc.want {
			t.Fatal(tc.kind, got, e)
		}
	}
}
