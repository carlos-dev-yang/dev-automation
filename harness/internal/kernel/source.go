package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// PreparedSource is an internal compiler input, derived from the successful
// preparation and current common reservation, never from transport assertions.
func (s *Service) PreparedSource(ctx context.Context, id domain.RunID) (domain.SourceBinding, error) {
	var source domain.SourceBinding
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		w, err := tx.ReadWorkspace(ctx, domain.WorkspaceID("stable:"+run.Request.ProjectID))
		if err != nil {
			return err
		}
		r, err := ownedStableView(ctx, tx, run, w)
		if err != nil {
			return err
		}
		source = viewSource(r)
		return nil
	})
	return source, err
}
func viewSource(r domain.Resource) domain.SourceBinding {
	s := r.StableView.Spec
	return domain.SourceBinding{ProjectID: s.ProjectID, RepoID: s.RepoID, Ref: s.StableRef, OID: s.OID, ObservedAt: r.StableView.ObservedAt}
}
func ownedStableView(ctx context.Context, tx ports.StateTx, run domain.Run, w domain.Workspace) (domain.Resource, error) {
	var r domain.Resource
	project, err := tx.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return r, err
	}
	if w.Mode != "stable_view" || w.ProjectID != project.ID || w.RepoID != project.RepoID || run.Request.RepoID != project.RepoID || w.Reservation != "held" || w.OwnerRunID != run.ID || w.Lifecycle != "active" {
		return r, domain.ErrUnauthorized
	}
	r, err = tx.ReadResource(ctx, "stable:"+project.ID)
	if err != nil {
		return r, err
	}
	if r.Kind != "stable_view" || r.OwnerProjectID != project.ID || r.OwnerRunID != "" || r.WorkspaceID != w.ID || r.State != "present" || r.StableView == nil {
		return r, domain.ErrConflict
	}
	v := r.StableView
	if v.Generation != w.Generation || v.Spec.Path != w.Path || v.Spec.RepoPath != project.RepoPath || v.Spec.CommonDir != project.CommonDir || v.Spec.StableRef != project.StableRef || !viewSource(r).Valid() {
		return r, domain.ErrConflict
	}
	effect, err := tx.ReadEffect(ctx, r.EffectID)
	if err != nil {
		return r, err
	}
	if effect.Kind != "prepare_stable_view" || effect.State != "succeeded" || effect.RunID != run.ID {
		return r, domain.ErrConflict
	}
	return r, nil
}
func executionSource(ctx context.Context, tx ports.StateTx, run domain.Run, w domain.Workspace, plan domain.Plan) (domain.Resource, error) {
	if w.Mode != "stable_view" {
		if plan.Source != nil {
			return domain.Resource{}, domain.ErrConflict
		}
		return ownedWorktree(ctx, tx, run, w)
	}
	r, err := ownedStableView(ctx, tx, run, w)
	if err != nil {
		return r, err
	}
	source := viewSource(r)
	if !plan.Source.Equal(&source) {
		return r, domain.ErrConflict
	}
	return r, nil
}
func validatePlanSource(ctx context.Context, tx ports.StateTx, run domain.Run, plan domain.Plan) error {
	for _, step := range plan.Steps {
		if step.WorkspaceID == "" {
			if plan.Source != nil {
				return domain.ErrConflict
			}
			continue
		}
		w, err := tx.ReadWorkspace(ctx, step.WorkspaceID)
		if err != nil {
			return err
		}
		if w.Mode == "stable_view" || plan.Source != nil {
			if step.Mutable || plan.Workflow != "inquiry" {
				return domain.ErrUnauthorized
			}
			if _, err := executionSource(ctx, tx, run, w, plan); err != nil {
				return err
			}
		}
	}
	return nil
}
