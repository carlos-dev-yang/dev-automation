package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"path/filepath"
)

// PrepareWorktree accepts only a trusted registered-project resolution, never raw
// worker paths. It persists ownership and creation intent before any Git effect.
func (s *Service) PrepareWorktree(ctx context.Context, id domain.RunID, actor string, spec domain.WorktreeSpec) (domain.Resource, error) {
	if !spec.Valid(id) {
		return domain.Resource{}, domain.ErrInvalidRequest
	}
	resource := domain.Resource{ID: "workspace:" + string(id), OwnerRunID: id, WorkspaceID: domain.WorkspaceID("run:" + string(id)), EffectID: domain.EffectID("prepare-workspace:" + string(id)), Kind: "worktree", Ownership: "exclusive", CleanupPhase: "post_run", State: "planned", Version: 1, Worktree: spec}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		project, err := tx.ReadProject(ctx, run.Request.ProjectID)
		if err != nil {
			return err
		}
		if spec.RepoPath != project.RepoPath || spec.CommonDir != project.CommonDir || spec.Path != filepath.Join(project.WorkspaceRoot, "trees", string(id)) {
			return domain.ErrUnauthorized
		}
		previous, err := tx.ReadResource(ctx, resource.ID)
		if err == nil {
			if previous.Worktree != spec {
				return domain.ErrConflict
			}
			resource = previous
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if run.CancelRequested || (run.Status != domain.RunPlanning && run.Status != domain.RunActive) {
			return domain.ErrConflict
		}
		w := domain.Workspace{ID: resource.WorkspaceID, CreatedForRunID: id, ProjectID: run.Request.ProjectID, RepoID: run.Request.RepoID, Path: spec.Path, Mode: "run_worktree", Lifecycle: "active", Reservation: "blocked", OwnerEffectID: resource.EffectID}
		if err := tx.InsertWorkspace(ctx, w); err != nil {
			return err
		}
		payload, err := domain.EncodeStrict(spec)
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: resource.EffectID, RunID: id, Kind: "prepare_workspace", Key: string(resource.EffectID), State: "pending", Payload: string(payload), CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		if err := s.checkpointEvent(ctx, tx, id, "failure_policy", domain.Checkpoint{Intent: "archive", Version: run.Version}); err != nil {
			return err
		}
		return tx.InsertResource(ctx, resource)
	})
	return resource, err
}
func (s *Service) BeginWorkspacePreparation(ctx context.Context, id domain.EffectID) (domain.Resource, error) {
	var resource domain.Resource
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		effect, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if effect.Kind != "prepare_workspace" || effect.State != "pending" {
			return domain.ErrConflict
		}
		run, err := tx.ReadRun(ctx, effect.RunID)
		if err != nil {
			return err
		}
		if run.CancelRequested || run.Status.Terminal() {
			return domain.ErrConflict
		}
		resource, err = tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		if resource.State != "planned" {
			return domain.ErrConflict
		}
		resource.State = "creating"
		if err := tx.CASResource(ctx, resource, resource.Version); err != nil {
			return err
		}
		resource.Version++
		return tx.SetEffectState(ctx, id, "pending", "executing")
	})
	return resource, err
}
func (s *Service) RecordWorkspacePrepared(ctx context.Context, id domain.EffectID, observed domain.WorktreeSpec) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		resource, err := tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		if observed != resource.Worktree {
			return domain.ErrConflict
		}
		effect, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if resource.State == "present" && effect.State == "succeeded" {
			return nil
		}
		if (resource.State != "creating" && resource.State != "unknown") || (effect.State != "executing" && effect.State != "unknown") {
			return domain.ErrConflict
		}
		resource.State = "present"
		if err := tx.CASResource(ctx, resource, resource.Version); err != nil {
			return err
		}
		if err := tx.CompleteWorkspacePreparation(ctx, resource.WorkspaceID, id); err != nil {
			return err
		}
		return tx.SetEffectState(ctx, id, effect.State, "succeeded")
	})
}

// RecordWorkspaceUnknown keeps the blocked workspace and original effect; it never respawns.
func (s *Service) RecordWorkspaceUnknown(ctx context.Context, id domain.EffectID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		r, err := tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if r.State == "unknown" && e.State == "unknown" {
			return nil
		}
		if r.State != "creating" || e.State != "executing" {
			return domain.ErrConflict
		}
		r.State = "unknown"
		if err := tx.CASResource(ctx, r, r.Version); err != nil {
			return err
		}
		return tx.SetEffectState(ctx, id, "executing", "unknown")
	})
}
