package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestRuntimeResourceMigrationPreservesExistingWorktreeOwnership(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := migrations.ReadFile("migrations/010_resources.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, schema, ok := strings.Cut(string(legacy), "CREATE TABLE resources")
	if !ok {
		t.Fatal("legacy fixture schema missing")
	}
	r := domain.Resource{ID: "workspace:run", OwnerRunID: "run", WorkspaceID: "w", EffectID: "prepare", Kind: "worktree", Ownership: "exclusive", CleanupPhase: "post_run", State: "present", Version: 3, Worktree: domain.WorktreeSpec{RepoPath: "/repo", CommonDir: "/repo/.git", Path: "/managed/run", BaseOID: strings.Repeat("a", 40), Branch: "refs/heads/codex/run", OwnerToken: "original-owner"}}
	if err := s.Transact(ctx, func(tx ports.StateTx) error {
		if err := tx.InsertRun(ctx, domain.Run{ID: "run", Status: domain.RunPlanning, Version: 1, PlanRevision: 1, Request: domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Source: "test", ExternalKey: "one", Text: "request", Goal: domain.GoalValidated}}); err != nil {
			return err
		}
		if err := tx.InsertWorkspace(ctx, domain.Workspace{ID: "w", CreatedForRunID: "run", ProjectID: "p", RepoID: "r", Path: r.Worktree.Path, Mode: "run_worktree", Lifecycle: "active", Reservation: "held", OwnerRunID: "run", Generation: 7}); err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: "prepare", RunID: "run", Kind: "prepare_workspace", Key: "prepare", State: "succeeded", Payload: "{}"}); err != nil {
			return err
		}
		return tx.InsertResource(ctx, r)
	}); err != nil {
		t.Fatal(err)
	}
	// Seed the old schema directly: current adapter APIs target the current
	// columns, and must not grow compatibility writes into production paths.
	if _, err := s.db.ExecContext(ctx, "DROP TABLE resources; CREATE TABLE resources"+schema+"DELETE FROM schema_migrations WHERE version IN ('015_runtime_resources.sql','017_project_views.sql');"); err != nil {
		t.Fatal(err)
	}
	raw, err := domain.EncodeStrict(r.Worktree)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO resources(id,owner_run_id,workspace_id,effect_id,kind,ownership,cleanup_phase,state,version,identity_json) VALUES(?,?,?,?,?,?,?,?,?,?)`, r.ID, r.OwnerRunID, r.WorkspaceID, r.EffectID, r.Kind, r.Ownership, r.CleanupPhase, r.State, r.Version, string(raw)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	kept, err := s.ReadResource(ctx, r.ID)
	if err != nil || kept != r {
		t.Fatalf("ownership lost on migration: %+v %v", kept, err)
	}
	w, err := s.ReadWorkspace(ctx, "w")
	if err != nil || w.OwnerRunID != "run" || w.Generation != 7 || w.Reservation != "held" {
		t.Fatalf("reservation changed: %+v %v", w, err)
	}
}
