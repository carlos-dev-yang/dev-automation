package kernel

import (
	"context"
	"errors"
	"math"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) RetryFinalization(ctx context.Context, id domain.RunID, actor string, c domain.CleanupRetryCommand) (domain.CleanupRetryRecord, error) {
	var result domain.CleanupRetryRecord
	if err := c.Validate(); err != nil {
		return result, err
	}
	run, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return result, err
	}
	if actor == "" || run.Request.Actor != actor {
		return result, domain.ErrUnauthorized
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		var e error
		result, e = tx.FindCleanupRetry(ctx, id, c.CommandID)
		return e
	})
	if err == nil {
		if result.Command != c {
			return domain.CleanupRetryRecord{}, domain.ErrConflict
		}
		return result, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	final, err := s.store.ReadFinalization(ctx, id)
	if err != nil {
		return result, err
	}
	if err := s.verifyEvidence(ctx, final.Manifest); err != nil {
		return result, err
	}
	if err := s.verifyCleanupAttempts(ctx, id); err != nil {
		return result, err
	}
	resources, err := s.store.Resources(ctx, id)
	if err != nil {
		return result, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		return s.applyCleanupRetry(ctx, tx, id, actor, c, final, resources, &result)
	})
	if err != nil {
		return domain.CleanupRetryRecord{}, err
	}
	return result, nil
}

func (s *Service) applyCleanupRetry(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.CleanupRetryCommand, final domain.Finalization, resources []domain.Resource, result *domain.CleanupRetryRecord) error {
	current, prior, err := cleanupRetryOwner(ctx, tx, id, actor, c)
	if err != nil {
		return err
	}
	if prior != nil {
		*result = *prior
		return nil
	}
	f, err := tx.ReadFinalization(ctx, id)
	if err != nil {
		return err
	}
	if !current.Status.Terminal() || f.Status != "blocked" || f.Version != c.ExpectedFinalizationVersion || f.Version != final.Version || f.PolicyVersion != "local-v1" {
		return domain.ErrConflict
	}
	parent, err := tx.ReadEffect(ctx, f.EffectID)
	if err != nil {
		return err
	}
	if parent.RunID != id || parent.Kind != "post_run_finalize" || parent.State != "executing" {
		return domain.ErrConflict
	}
	if err := cleanupRetryQuiescent(ctx, tx, id, parent.ID); err != nil {
		return err
	}
	now := s.now().UTC().UnixMilli()
	grants, eligible, err := renewCleanupChildren(ctx, tx, current, resources, now)
	if err != nil {
		return err
	}
	if !eligible {
		return domain.ErrConflict
	}
	parent.ManagementDeadline = max(parent.ManagementDeadline, now+300000)
	if err := tx.WriteManagedEffect(ctx, parent, parent.State); err != nil {
		return err
	}
	f.Status = "running"
	f.NextEligibleAt = 0
	if err := tx.CASFinalization(ctx, f, f.Version); err != nil {
		return err
	}
	*result = domain.CleanupRetryRecord{RunID: id, Command: c, Actor: actor, EffectID: parent.ID, FinalizationVersion: f.Version + 1, ParentDeadline: parent.ManagementDeadline, Grants: grants, CreatedAt: now}
	if err := tx.InsertCleanupRetry(ctx, *result); err != nil {
		return err
	}
	raw, err := domain.EncodeStrict(result)
	if err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "finalization.retry_approved", EntityID: c.CommandID, Payload: string(raw), CreatedAt: now})
}

func cleanupRetryQuiescent(ctx context.Context, tx ports.StateTx, id domain.RunID, parent domain.EffectID) error {
	attempts, err := tx.Attempts(ctx, id)
	if err != nil {
		return err
	}
	for _, a := range attempts {
		if a.Status != domain.AttemptExited || !a.CleanupComplete {
			return domain.ErrConflict
		}
	}
	effects, err := tx.EffectsForRun(ctx, id)
	if err != nil {
		return err
	}
	for _, e := range effects {
		if e.ID == parent || (e.State != "executing" && e.State != "unknown") {
			continue
		}
		// Start outcome remains historical. Positive exit/collection and verified
		// artifacts supersede its uncertainty, never an in-flight deletion.
		settledStart := false
		if e.Kind == "start_attempt" {
			for _, a := range attempts {
				if a.ID == e.AttemptID && a.RunID == id {
					settledStart = true
					break
				}
			}
		}
		if !settledStart {
			return domain.ErrConflict
		}
	}
	return nil
}
func renewCleanupChildren(ctx context.Context, tx ports.StateTx, run domain.Run, resources []domain.Resource, now int64) ([]domain.CleanupEffectGrant, bool, error) {
	grants := []domain.CleanupEffectGrant{}
	eligible := false
	for _, snapshot := range resources {
		r, err := tx.ReadResource(ctx, snapshot.ID)
		if err != nil {
			return nil, false, err
		}
		if r.OwnerRunID != run.ID || r.Version != snapshot.Version {
			return nil, false, domain.ErrConflict
		}
		if r.State == "removed" || r.Ownership != "exclusive" || r.CleanupPhase != "post_run" {
			continue
		}
		keys := []string{}
		switch r.Kind {
		case "local_execution", "check_capture":
			keys = append(keys, cleanupKey(r.ID))
		case "worktree":
			if run.Status == domain.RunDone {
				keys = append(keys, preserveKey(r.ID), removeWorktreeKey(r.ID))
				removal, err := tx.ReadEffectByKey(ctx, removeWorktreeKey(r.ID))
				if err != nil && !errors.Is(err, domain.ErrNotFound) {
					return nil, false, err
				}
				if err == nil && removal.State == "succeeded" {
					var p worktreeCleanupPayload
					if err := domain.DecodeStrict([]byte(removal.Payload), &p); err != nil {
						return nil, false, err
					}
					if _, err := confirmedBranchIntegration(ctx, tx, r, p.Request.ExpectedTip); err == nil {
						keys = append(keys, removeBranchKey(r.ID))
					} else if !errors.Is(err, domain.ErrNotFound) && !errors.Is(err, domain.ErrConflict) {
						return nil, false, err
					}
				}
			}
		}
		for _, key := range keys {
			e, err := tx.ReadEffectByKey(ctx, key)
			if errors.Is(err, domain.ErrNotFound) {
				eligible = true
				break
			}
			if err != nil {
				return nil, false, err
			}
			if e.RunID != run.ID {
				return nil, false, domain.ErrConflict
			}
			if e.State == "succeeded" {
				continue
			}
			grant, err := renewCleanupEffect(ctx, tx, e, now)
			if err != nil {
				return nil, false, err
			}
			grants = append(grants, grant)
			eligible = true
			break
		}
	}
	return grants, eligible, nil
}
func renewCleanupEffect(ctx context.Context, tx ports.StateTx, e domain.Effect, now int64) (domain.CleanupEffectGrant, error) {
	var grant domain.CleanupEffectGrant
	if (e.State != "failed" && e.State != "pending") || e.ExecutionTries < 0 || e.ExecutionTries > math.MaxInt-2 {
		return grant, domain.ErrConflict
	}
	grant = domain.CleanupEffectGrant{EffectID: e.ID, SpentTries: e.ExecutionTries, PreviousLimit: e.CleanupAttemptLimit(), NewLimit: e.ExecutionTries + 2, PreviousDeadline: e.ManagementDeadline, NewDeadline: now + 30000}
	e.CleanupTryLimit = grant.NewLimit
	e.ManagementDeadline = grant.NewDeadline
	e.NextEligibleAt = 0
	return grant, tx.WriteManagedEffect(ctx, e, e.State)
}

func cleanupRetryOwner(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.CleanupRetryCommand) (domain.Run, *domain.CleanupRetryRecord, error) {
	current, err := tx.ReadRun(ctx, id)
	if err != nil {
		return current, nil, err
	}
	if current.Request.Actor != actor {
		return current, nil, domain.ErrUnauthorized
	}
	prior, err := tx.FindCleanupRetry(ctx, id, c.CommandID)
	if err == nil {
		if prior.Command != c {
			return current, nil, domain.ErrConflict
		}
		return current, &prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return current, nil, err
	}
	return current, nil, nil
}

func (s *Service) verifyCleanupAttempts(ctx context.Context, id domain.RunID) error {
	var snapshot terminalSnapshot
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		effects, err := tx.EffectsForRun(ctx, id)
		if err != nil {
			return err
		}
		for _, effect := range effects {
			if effect.Kind != "start_attempt" || (effect.State != "unknown" && effect.State != "executing") {
				continue
			}
			attempt, err := tx.ReadAttempt(ctx, effect.AttemptID)
			if err != nil {
				return err
			}
			if attempt.RunID != id {
				return domain.ErrConflict
			}
			snapshot.attempts = append(snapshot.attempts, attempt)
		}
		return snapshot.collectAttemptEvidence(ctx, tx)
	})
	if err != nil {
		return err
	}
	return s.verifyTerminalEvidence(ctx, snapshot)
}
