package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func syncKey(id domain.RunID) string { return "git_sync:" + string(id) }
func readSync(ctx context.Context, tx ports.StateTx, id domain.RunID) (domain.SyncRecord, domain.Effect, error) {
	var r domain.SyncRecord
	e, err := tx.ReadRemoteActionEffect(ctx, id, "git_sync")
	if err != nil {
		return r, e, err
	}
	if err := domain.DecodeStrict([]byte(e.Payload), &r); err != nil {
		return r, e, err
	}
	if e.Kind != "git_sync" || e.RunID != id || e.ID != r.EffectID || r.RunID != id || r.Status != e.State || r.Remote.PolicyVersion != "sync-v1" || r.TargetRef != "refs/heads/codex/"+string(id) {
		return r, e, domain.ErrConflict
	}
	return r, e, nil
}
func (s *Service) ReadSync(ctx context.Context, id domain.RunID, actor string) (domain.SyncRecord, error) {
	var result domain.SyncRecord
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		result, _, err = readSync(ctx, tx, id)
		return err
	})
	return result, err
}

// RequestSync grants a single post-validation work-branch push. Registering the
// remote alone grants no action; this command does not rewrite the original goal.
func (s *Service) RequestSync(ctx context.Context, id domain.RunID, actor string, c domain.SyncCommand) (domain.SyncRecord, error) {
	var result domain.SyncRecord
	if err := c.Validate(); err != nil {
		return result, err
	}
	prior, err := s.ReadSync(ctx, id, actor)
	if err == nil {
		if prior.Command != c {
			return result, domain.ErrConflict
		}
		return prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	accepted, err := s.ReadValidatedResult(ctx, id, actor)
	if err != nil {
		return result, err
	}
	if accepted.Candidate.Target.Commit.OID != c.CandidateOID {
		return result, domain.ErrConflict
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		prior, _, err := readSync(ctx, tx, id)
		if err == nil {
			if prior.Actor != actor || prior.Command != c {
				return domain.ErrConflict
			}
			result = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		result, err = s.prepareSync(ctx, tx, id, actor, c, accepted)
		if err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: result.EffectID, RunID: id, Kind: "git_sync", Key: syncKey(id), State: "pending", Payload: string(raw), CreatedAt: result.CreatedAt}); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "sync.requested", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	})
	if err != nil {
		return domain.SyncRecord{}, err
	}
	return result, nil
}
func (s *Service) prepareSync(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.SyncCommand, accepted ValidatedResult) (domain.SyncRecord, error) {
	var result domain.SyncRecord
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return result, err
	}
	project, err := tx.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return result, err
	}
	remote, err := tx.ReadSyncRemote(ctx, project.ID, c.RemoteID)
	if err != nil {
		return result, err
	}
	if actor == "" || run.Request.Actor != actor || project.Owner != actor || remote.Owner != actor {
		return result, domain.ErrUnauthorized
	}
	ref := "refs/heads/codex/" + string(id)
	if run.Version != c.ExpectedRunVersion || !canApproveSync(run) || run.CancelRequested || ref == remote.Registration.StableRef || ref == project.StableRef {
		return result, domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, accepted.Candidate.StepID)
	if err != nil {
		return result, err
	}
	if !reflect.DeepEqual(candidate, accepted.Candidate) {
		return result, domain.ErrConflict
	}
	return domain.SyncRecord{EffectID: domain.EffectID(syncKey(id)), RunID: id, Actor: actor, Command: c, Remote: remote, Project: project, TargetRef: ref, PlanRevision: run.PlanRevision, Candidate: candidate, BatchID: accepted.Verification.ID, ContractHash: accepted.Verification.ContractHash, Status: "pending", CreatedAt: s.now().UTC().UnixMilli()}, nil
}

func (s *Service) CancelSync(ctx context.Context, id domain.RunID, actor string, version int64) (domain.SyncRecord, error) {
	var result domain.SyncRecord
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		if version <= 0 || run.Version != version {
			return domain.ErrConflict
		}
		current, e, err := readSync(ctx, tx, id)
		if err != nil {
			return err
		}
		if e.State == "cancelled" {
			result = current
			return nil
		}
		if e.State != "pending" {
			return domain.ErrConflict
		}
		current.Status = "cancelled"
		result = current
		return saveSync(ctx, tx, e, current, s.now().UTC().UnixMilli())
	})
	return result, err
}

func saveSync(ctx context.Context, tx ports.StateTx, e domain.Effect, r domain.SyncRecord, now int64) error {
	from := e.State
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	e.State, e.Payload = r.Status, string(raw)
	if err := tx.WriteManagedEffect(ctx, e, from); err != nil {
		return err
	}
	if err := tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "sync." + r.Status, EntityID: string(e.ID), Payload: string(raw), CreatedAt: now}); err != nil {
		return err
	}
	return advanceSyncedGoal(ctx, tx, r, now)
}
