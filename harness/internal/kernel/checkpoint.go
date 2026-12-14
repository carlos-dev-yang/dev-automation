package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// ControlCheckpoint separates a stop decision from subsequent restoration or
// explicit publication of an unverified OID. It never reopens a terminal Run.
func (s *Service) ControlCheckpoint(ctx context.Context, id domain.RunID, actor, action string, version int64, cmd *domain.SyncCommand) (any, error) {
	if s.checkpoints == nil {
		return nil, domain.ErrUnsupported
	}
	if actor == "" || id == "" || (action != "resume_checkpoint" && (action == "publish_checkpoint") != (cmd != nil)) {
		return nil, domain.ErrInvalidRequest
	}
	intent := map[string]string{"cancel_discard": "discard", "cancel_archive": "archive", "pause": "pause"}[action]
	if intent != "" {
		if version <= 0 {
			return nil, domain.ErrInvalidRequest
		}
		err := s.store.Transact(ctx, func(tx ports.StateTx) error { return s.stopWithIntent(ctx, tx, id, actor, version, intent) })
		return domain.Checkpoint{Intent: intent, Version: version}, err
	}
	return s.useCheckpoint(ctx, id, actor, action, version, cmd)
}
func (s *Service) useCheckpoint(ctx context.Context, id domain.RunID, actor, action string, version int64, cmd *domain.SyncCommand) (any, error) {
	var q checkpointRequest
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		raw, err := tx.CheckpointEvent(ctx, id, "saved")
		if errors.Is(err, domain.ErrNotFound) && action == "checkpoint" {
			raw, err = tx.CheckpointEvent(ctx, id, "intent")
		}
		if err != nil {
			return err
		}
		if err := domain.DecodeStrict([]byte(raw), &q.cp); err != nil {
			return err
		}
		if action == "checkpoint" {
			return nil
		}
		if !run.Status.Terminal() || q.cp.OID == "" || version != run.Version {
			return domain.ErrConflict
		}
		q.resource, err = tx.ReadResource(ctx, "workspace:"+string(id))
		if err != nil {
			return err
		}
		if q.resource.OwnerRunID != id || q.resource.State != "removed" {
			return domain.ErrConflict
		}
		q.project, err = tx.ReadProject(ctx, run.Request.ProjectID)
		if err != nil {
			return err
		}
		if q.project.Owner != actor || q.project.CommonDir != q.resource.Worktree.CommonDir || q.project.RepoPath != q.resource.Worktree.RepoPath {
			return domain.ErrUnauthorized
		}
		switch action {
		case "resume_checkpoint":
			if cmd == nil {
				return nil
			}
			return q.recoverySource(ctx, tx, run, *cmd)
		case "publish_checkpoint":
			return s.authorizeCheckpoint(ctx, tx, run, cmd, &q)
		default:
			return domain.ErrUnsupported
		}
	})
	if err != nil {
		return nil, err
	}
	return s.applyCheckpoint(ctx, id, action, q, cmd)

}

type checkpointRequest struct {
	paths     []string
	resource  domain.Resource
	cp        domain.Checkpoint
	project   domain.Project
	remote    domain.SyncRemote
	issue     bool
	published bool
}

func (s *Service) authorizeCheckpoint(ctx context.Context, tx ports.StateTx, r domain.Run, c *domain.SyncCommand, q *checkpointRequest) error {
	if c.Validate() != nil || c.ExpectedRunVersion != r.Version || c.CandidateOID != q.cp.OID {
		return domain.ErrInvalidRequest
	}
	remote, err := tx.ReadSyncRemote(ctx, q.project.ID, c.RemoteID)
	if err != nil {
		return err
	}
	if remote.Owner != r.Request.Actor || remote.PolicyVersion != "sync-v1" || remote.Registration.ProjectID != q.project.ID || remote.Registration.ID != c.RemoteID {
		return domain.ErrUnauthorized
	}
	if r.Request.Routing != nil {
		q.paths = r.Request.Routing.Assessment.Paths
	}
	q.remote = remote
	raw, err := tx.CheckpointEvent(ctx, r.ID, "publishing")
	if errors.Is(err, domain.ErrNotFound) {
		q.issue = true
		return s.checkpointEvent(ctx, tx, r.ID, "publishing", c)
	}
	if err != nil {
		return err
	}
	var previous domain.SyncCommand
	if domain.DecodeStrict([]byte(raw), &previous) != nil || previous != *c {
		return domain.ErrConflict
	}
	saved, err := tx.CheckpointEvent(ctx, r.ID, "published")
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if raw != saved {
		return domain.ErrConflict
	}
	q.published = true
	return nil
}

func (q *checkpointRequest) recoverySource(ctx context.Context, tx ports.StateTx, run domain.Run, c domain.SyncCommand) error {
	if c.Validate() != nil || c.ExpectedRunVersion != run.Version || c.CandidateOID != q.cp.OID {
		return domain.ErrInvalidRequest
	}
	raw, err := tx.CheckpointEvent(ctx, run.ID, "published")
	if err != nil {
		return err
	}
	var published domain.SyncCommand
	if domain.DecodeStrict([]byte(raw), &published) != nil || published.RemoteID != c.RemoteID || published.CandidateOID != c.CandidateOID {
		return domain.ErrConflict
	}
	q.remote, err = tx.ReadSyncRemote(ctx, q.project.ID, c.RemoteID)
	if err != nil {
		return err
	}
	if q.remote.Owner != run.Request.Actor || q.remote.PolicyVersion != "sync-v1" || q.remote.Registration.ID != c.RemoteID || q.remote.Registration.ProjectID != q.project.ID {
		return domain.ErrUnauthorized
	}
	if run.Request.Routing != nil {
		q.paths = run.Request.Routing.Assessment.Paths
	}
	return nil
}

func (s *Service) applyCheckpoint(ctx context.Context, id domain.RunID, action string, q checkpointRequest, cmd *domain.SyncCommand) (any, error) {
	var err error
	switch action {
	case "resume_checkpoint":
		if cmd != nil {
			if err := s.checkpoints.RecoverCheckpoint(ctx, q.project, q.remote, q.resource, q.cp, q.paths); err != nil {
				return nil, err
			}
		}
		return s.checkpoints.RestoreCheckpoint(ctx, q.resource, q.cp)
	case "publish_checkpoint":
		if err := s.checkpoints.PublishCheckpoint(ctx, q.project, q.remote, q.resource, q.cp, q.paths, q.issue, q.published); err != nil {
			return nil, err
		}
		if q.published {
			return q.cp, nil
		}
		first := false
		err = s.store.Transact(ctx, func(tx ports.StateTx) error {
			_, err := tx.CheckpointEvent(ctx, id, "published")
			if errors.Is(err, domain.ErrNotFound) {
				first = true
				return s.checkpointEvent(ctx, tx, id, "published", cmd)
			}
			return err
		})
		if err == nil && first {
			err = s.checkpoints.RetirePublishedRef(ctx, q.resource, q.cp)
		}
	}
	return q.cp, err
}
