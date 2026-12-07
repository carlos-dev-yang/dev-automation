package integration_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

type fixtureInspector struct{}

func (fixtureInspector) InspectProject(_ context.Context, r domain.ProjectRegistration) (domain.Project, error) {
	return domain.Project{ID: r.ID, RepoID: r.RepoID, RepoPath: r.RepoPath, CommonDir: filepath.Join(r.RepoPath, ".git"), StableRef: r.StableRef, WorkspaceRoot: r.WorkspaceRoot}, nil
}
func registerProject(t *testing.T, store *sqlite.Store, actor, id, repo string) {
	t.Helper()
	svc := testService(store, kernel.WithOperators([]string{actor}), kernel.WithProjectInspector(fixtureInspector{}))
	_, err := svc.RegisterProject(context.Background(), actor, domain.ProjectRegistration{ID: id, RepoID: repo, RepoPath: t.TempDir(), WorkspaceRoot: t.TempDir(), StableRef: "refs/heads/main"})
	if err != nil {
		t.Fatal(err)
	}
}
func TestIntakeRequiresRegisteredProjectOwnerAndRepository(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := testService(store)
	request := domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "one", ProjectID: "p", RepoID: "r", Text: "work", Goal: domain.GoalAnswer}
	if _, err := svc.Submit(ctx, request); err == nil {
		t.Fatal("unknown project admitted")
	}
	registerProject(t, store, "owner", "p", "r")
	request.Actor = "stranger"
	if _, err := svc.Submit(ctx, request); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("foreign actor admitted: %v", err)
	}
	request.Actor = "owner"
	request.RepoID = "other"
	if _, err := svc.Submit(ctx, request); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("repository substitution admitted: %v", err)
	}
	request.RepoID = "r"
	if _, err := svc.Submit(ctx, request); err != nil {
		t.Fatal(err)
	}
}

func TestProjectCannotAliasGlobalActivationScope(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := testService(store, kernel.WithOperators([]string{"owner"}), kernel.WithProjectInspector(fixtureInspector{}))
	_, err = svc.RegisterProject(ctx, "owner", domain.ProjectRegistration{ID: "global", RepoID: "r", RepoPath: t.TempDir(), WorkspaceRoot: t.TempDir(), StableRef: "refs/heads/main"})
	if !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatalf("project captured global activation namespace: %v", err)
	}
	if _, err := store.ReadProject(ctx, "global"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("reserved project persisted: %v", err)
	}
}
