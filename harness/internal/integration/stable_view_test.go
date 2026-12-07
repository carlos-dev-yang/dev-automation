package integration_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

// A shared view uses the same persistent reservation as work execution. A Run's
// cancellation must neither delete project-owned data nor leave an idle lease.
func TestStableViewPreparationOwnsCommonReservationAcrossCancellation(t *testing.T) {
	for _, started := range []bool{false, true} {
		t.Run(map[bool]string{false: "before_prepare", true: "during_prepare"}[started], func(t *testing.T) {
			state, _, _ := plannedRun(t)
			ctx := context.Background()
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(state, kernel.WithEvidence(fs))
			first, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "query-one", ProjectID: "p", RepoID: "r", Text: "explain", Goal: domain.GoalAnswer})
			if err != nil {
				t.Fatal(err)
			}
			second, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "query-two", ProjectID: "p", RepoID: "r", Text: "explain next", Goal: domain.GoalAnswer})
			if err != nil {
				t.Fatal(err)
			}
			project, err := state.ReadProject(ctx, "p")
			if err != nil {
				t.Fatal(err)
			}
			spec := domain.StableViewSpec{ProjectID: "p", RepoID: "r", RepoPath: project.RepoPath, CommonDir: project.CommonDir, Path: domain.StableViewPath(project.WorkspaceRoot, "p"), StableRef: project.StableRef, OID: strings.Repeat("a", 40), OwnerToken: "project-view-owner"}
			resource, err := svc.PrepareStableView(ctx, first.ID, "owner", spec)
			if err != nil {
				t.Fatal(err)
			}
			if resource.OwnerRunID != "" || resource.OwnerProjectID != "p" {
				t.Fatal("view owned by one Run")
			}
			if _, err := svc.PrepareStableView(ctx, second.ID, "owner", spec); err == nil {
				t.Fatal("second Run stole view")
			}
			var request domain.StableViewRequest
			provider := &uncertainStableView{}
			if started {
				driver := kernel.NewStableViewDriver(svc, provider)
				if err := driver.PrepareEffect(ctx, resource.EffectID); err == nil {
					t.Fatal("lost preparation response hidden")
				}
				request = provider.request
			}
			if err := svc.Cancel(ctx, first.ID, "owner"); err != nil {
				t.Fatal(err)
			}
			if started {
				if _, err := svc.FinishRun(ctx, first.ID); err == nil {
					t.Fatal("terminal before unknown view preparation stopped")
				}
				provider.confirmed = true
				if err := kernel.NewStableViewDriver(svc, provider).RecoverEffect(ctx, resource.EffectID); err != nil {
					t.Fatal(err)
				}
				if provider.calls != 1 {
					t.Fatal("unknown stable preparation repeated")
				}
			}
			if _, err := svc.FinishRun(ctx, first.ID); err != nil {
				t.Fatal(err)
			}
			w, err := state.ReadWorkspace(ctx, resource.WorkspaceID)
			if err != nil || w.Reservation != "free" {
				t.Fatalf("cancelled inquiry leaked lease: %+v %v", w, err)
			}
			resources, err := state.Resources(ctx, first.ID)
			if err != nil || len(resources) != 0 {
				t.Fatalf("project view entered Run disposal: %+v %v", resources, err)
			}
			spec.OID = strings.Repeat("b", 40)
			next, err := svc.PrepareStableView(ctx, second.ID, "owner", spec)
			if err != nil {
				t.Fatal(err)
			}
			if next.ID != resource.ID || next.WorkspaceID != resource.WorkspaceID {
				t.Fatal("created per-query workspace")
			}
			nextRequest, err := svc.BeginStableViewPreparation(ctx, next.EffectID)
			if err != nil {
				t.Fatal(err)
			}
			if nextRequest.Generation != 2 || (started && nextRequest.PreviousOID != strings.Repeat("a", 40)) || (!started && nextRequest.PreviousOID != "") {
				t.Fatalf("lost prepared source generation: %+v", nextRequest)
			}
			if err := svc.RecordStableViewPrepared(ctx, resource.EffectID, request.Spec); err == nil {
				t.Fatal("late preparation replaced current generation")
			}
			if err := svc.RecordStableViewPrepared(ctx, next.EffectID, nextRequest.Spec); err != nil {
				t.Fatal(err)
			}
			w, err = state.ReadWorkspace(ctx, next.WorkspaceID)
			if err != nil || w.Generation != 2 || w.OwnerRunID != second.ID || w.Reservation != "held" {
				t.Fatalf("prepared lease detached from Run: %+v %v", w, err)
			}
		})
	}
}

type uncertainStableView struct {
	request   domain.StableViewRequest
	confirmed bool
	calls     int
}

func (p *uncertainStableView) PrepareView(_ context.Context, r domain.StableViewRequest) (domain.StableViewSpec, error) {
	p.request = r
	p.calls++
	return domain.StableViewSpec{}, errors.New("lost preparation result")
}
func (p *uncertainStableView) ObserveViewPrepared(_ context.Context, r domain.StableViewRequest) (domain.StableViewSpec, error) {
	if !p.confirmed || r != p.request {
		return domain.StableViewSpec{}, domain.ErrConflict
	}
	return r.Spec, nil
}

func (p *uncertainStableView) ObserveViewUnstarted(context.Context, domain.StableViewRequest) error {
	return domain.ErrConflict
}

type rejectedStableView struct {
	clean bool
	calls int
}

func (p *rejectedStableView) PrepareView(context.Context, domain.StableViewRequest) (domain.StableViewSpec, error) {
	p.calls++
	return domain.StableViewSpec{}, errors.Join(domain.ErrPreparationNotStarted, domain.ErrConflict)
}
func (p *rejectedStableView) ObserveViewPrepared(context.Context, domain.StableViewRequest) (domain.StableViewSpec, error) {
	return domain.StableViewSpec{}, domain.ErrConflict
}
func (p *rejectedStableView) ObserveViewUnstarted(context.Context, domain.StableViewRequest) error {
	if !p.clean {
		return domain.ErrConflict
	}
	return nil
}

func TestRejectedStablePreparationCanReleaseAfterReadOnlyRecovery(t *testing.T) {
	state, _, _ := plannedRun(t)
	ctx := context.Background()
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := testService(state, kernel.WithEvidence(fs))
	run, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", Source: "cli", ExternalKey: "rejected-view", ProjectID: "p", RepoID: "r", Text: "explain", Goal: domain.GoalAnswer})
	if err != nil {
		t.Fatal(err)
	}
	project, err := state.ReadProject(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	spec := domain.StableViewSpec{ProjectID: "p", RepoID: "r", RepoPath: project.RepoPath, CommonDir: project.CommonDir, Path: domain.StableViewPath(project.WorkspaceRoot, "p"), StableRef: project.StableRef, OID: strings.Repeat("a", 40), OwnerToken: "project-view-owner"}
	resource, err := svc.PrepareStableView(ctx, run.ID, "owner", spec)
	if err != nil {
		t.Fatal(err)
	}
	provider := &rejectedStableView{}
	driver := kernel.NewStableViewDriver(svc, provider)
	if err := driver.PrepareEffect(ctx, resource.EffectID); !errors.Is(err, domain.ErrPreparationNotStarted) {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := driver.RecoverEffect(ctx, resource.EffectID); err == nil {
		t.Fatal("released dirty or foreign prior view")
	}
	if _, err := svc.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("terminal before source reinspection")
	}
	provider.clean = true
	if err := kernel.NewStableViewDriver(testService(state, kernel.WithEvidence(fs)), provider).RecoverEffect(ctx, resource.EffectID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	w, err := state.ReadWorkspace(ctx, resource.WorkspaceID)
	if err != nil || w.Reservation != "free" || provider.calls != 1 {
		t.Fatalf("recovery repeated preparation or leaked lease: %+v calls=%d %v", w, provider.calls, err)
	}
}
