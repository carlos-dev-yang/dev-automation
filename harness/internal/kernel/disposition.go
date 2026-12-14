package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"path/filepath"
	"time"
)

func WithCheckpoints(c ports.CheckpointStore) Option { return func(s *Service) { s.checkpoints = c } }
func (s *Service) checkpointEvent(ctx context.Context, tx ports.StateTx, id domain.RunID, kind string, value any) error {
	raw, err := domain.EncodeStrict(value)
	if err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "checkpoint." + kind, EntityID: string(id), Payload: string(raw), CreatedAt: s.now().UnixMilli()})
}

type disposition struct {
	intent     domain.Checkpoint
	resource   domain.Resource
	generation int64
	parent     domain.Effect
	paths      []string
}

func (d *FinalizationDriver) disposeTerminal(ctx context.Context, id domain.RunID, r domain.Resource) (bool, error) {
	run, err := d.service.store.ReadRun(ctx, id)
	if err != nil || run.Status == domain.RunDone {
		return false, err
	}
	if d.service.checkpoints == nil {
		return true, nil
	}
	var g disposition
	err = d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		kind := "intent"
		if run.Status == domain.RunFailed {
			kind = "failure_policy"
		}
		raw, err := tx.CheckpointEvent(ctx, id, kind)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := domain.DecodeStrict([]byte(raw), &g.intent); err != nil {
			return err
		}
		return g.acquire(ctx, tx, run, r, d.service.now().UnixMilli())
	})
	if err != nil || g.resource.ID == "" {
		return true, err
	}
	work, cancel := context.WithDeadline(ctx, time.UnixMilli(g.parent.ManagementDeadline))
	defer cancel()
	cp, err := d.service.checkpoints.Dispose(work, g.resource, g.intent.Intent, g.intent.Version, g.paths)
	if err != nil {
		return true, err
	}
	return true, d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		if cp.Intent != g.intent.Intent || cp.Version != g.intent.Version {
			return domain.ErrConflict
		}
		if err := tx.MarkWorkspaceRemoved(ctx, r.WorkspaceID, g.parent.ID, g.generation); err != nil {
			return err
		}
		g.resource.State = "removed"
		if err := tx.CASResource(ctx, g.resource, g.resource.Version); err != nil {
			return err
		}
		return d.service.checkpointEvent(ctx, tx, id, "saved", cp)
	})
}

func (g *disposition) acquire(ctx context.Context, tx ports.StateTx, run domain.Run, r domain.Resource, now int64) error {
	current, err := tx.ReadRun(ctx, run.ID)
	if err != nil {
		return err
	}
	if current.Version != run.Version || current.Status != run.Status || !run.Status.Terminal() || run.Version <= g.intent.Version || r.OwnerRunID != run.ID || !r.Worktree.Valid(run.ID) || r.Ownership != "exclusive" || r.CleanupPhase != "post_run" {
		return domain.ErrConflict
	}
	f, err := tx.ReadFinalization(ctx, run.ID)
	if err != nil {
		return err
	}
	g.parent, err = tx.ReadEffect(ctx, f.EffectID)
	if err != nil {
		return err
	}
	if g.parent.State != "executing" || g.parent.ManagementDeadline <= now || g.parent.RunID != run.ID {
		return domain.ErrConflict
	}
	a, err := tx.Attempts(ctx, run.ID)
	if err != nil {
		return err
	}
	for _, attempt := range a {
		if attempt.Status != domain.AttemptExited || !attempt.CleanupComplete || !attempt.TokenRevoked {
			return domain.ErrConflict
		}
	}
	if run.Request.Routing != nil {
		g.paths = run.Request.Routing.Assessment.Paths
	}
	return g.retire(ctx, tx, run, r)
}
func (g *disposition) retire(ctx context.Context, tx ports.StateTx, run domain.Run, r domain.Resource) error {
	p, err := tx.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return err
	}
	w, err := tx.ReadWorkspace(ctx, r.WorkspaceID)
	if err != nil {
		return err
	}
	actual, err := tx.ReadResource(ctx, r.ID)
	if err != nil {
		return err
	}
	if actual.Version != r.Version || actual.Worktree != r.Worktree || actual.State != r.State || w.CreatedForRunID != run.ID || w.Mode != "run_worktree" || w.ProjectID != p.ID || w.RepoID != p.RepoID || w.Path != r.Worktree.Path || p.RepoPath != r.Worktree.RepoPath || p.CommonDir != r.Worktree.CommonDir || p.StableRef == r.Worktree.Branch || p.Owner != run.Request.Actor || w.Path != filepath.Join(p.WorkspaceRoot, "trees", string(run.ID)) {
		return domain.ErrConflict
	}
	if r.State == "planned" {
		return g.releaseUnstarted(ctx, tx, run, r, w)

	}
	if r.State == "present" {
		if err := tx.RetireWorkspace(ctx, w.ID, run.ID, g.parent.ID, w.Generation); err != nil {
			return err
		}
		r.State = "retiring"
		if err := tx.CASResource(ctx, r, r.Version); err != nil {
			return err
		}
		r.Version++
	} else if r.State != "retiring" || w.Lifecycle != "retiring" || w.OwnerEffectID != g.parent.ID {
		return domain.ErrConflict
	}
	g.resource = r
	g.generation = w.Generation
	return nil
}

func (g *disposition) releaseUnstarted(ctx context.Context, tx ports.StateTx, run domain.Run, r domain.Resource, w domain.Workspace) error {
	effect, err := tx.ReadEffect(ctx, r.EffectID)
	if err != nil {
		return err
	}
	if effect.RunID != run.ID || effect.Kind != "prepare_workspace" || effect.State != "cancelled" || w.Generation != 0 {
		return domain.ErrConflict
	}
	if err := tx.CompleteWorkspacePreparation(ctx, w.ID, r.EffectID); err != nil {
		return err
	}
	if err := tx.RetireWorkspace(ctx, w.ID, run.ID, g.parent.ID, 0); err != nil {
		return err
	}
	if err := tx.MarkWorkspaceRemoved(ctx, w.ID, g.parent.ID, 0); err != nil {
		return err
	}
	r.State = "removed"
	return tx.CASResource(ctx, r, r.Version)
}
