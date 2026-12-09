package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithPRMerger(m ports.PRMerger) Option   { return func(s *Service) { s.prMerger = m } }
func mergeRequestKey(id domain.RunID) string { return "merge_pr:" + string(id) }
func readPRMerge(ctx context.Context, tx ports.StateTx, id domain.RunID) (domain.PRMergeRecord, domain.Effect, error) {
	var r domain.PRMergeRecord
	e, err := tx.ReadRemoteActionEffect(ctx, id, "merge_pr")
	if err != nil {
		return r, e, err
	}
	if err := domain.DecodeStrict([]byte(e.Payload), &r); err != nil {
		return r, e, err
	}
	if e.Kind != "merge_pr" || e.RunID != id || r.RunID != id || e.ID != r.EffectID || e.State != r.Status || r.Command.Validate() != nil || !r.Request().Valid() || !mergeApprovalMatches(r) {
		return r, e, domain.ErrConflict
	}
	return r, e, nil
}
func mergeApprovalMatches(r domain.PRMergeRecord) bool {
	a, b := r.Command, r.Approval.Command
	a.CommandID, a.Reason, a.ExpectedRunVersion = b.CommandID, b.Reason, b.ExpectedRunVersion
	return a == b && r.Approval.RunID == r.RunID && r.Approval.Actor == r.Actor && r.Approval.Status == "succeeded" && acceptancePublicationMatches(r.Approval, r.Approval.Result)
}
func (s *Service) ReadPRMerge(ctx context.Context, id domain.RunID, actor string) (domain.PRMergeRecord, error) {
	var result domain.PRMergeRecord
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		result, _, err = readPRMerge(ctx, tx, id)
		return err
	})
	return result, err
}
func (s *Service) RequestPRMerge(ctx context.Context, id domain.RunID, actor string, c domain.AcceptancePublishCommand) (domain.PRMergeRecord, error) {
	var result domain.PRMergeRecord
	if err := c.Validate(); err != nil {
		return result, err
	}
	if !s.operators[actor] {
		return result, domain.ErrUnauthorized
	}
	prior, err := s.ReadPRMerge(ctx, id, actor)
	if err == nil {
		if prior.Command != c {
			return result, domain.ErrConflict
		}
		return prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if s.prMerger == nil || s.remoteCommitReader == nil || s.integrationInspector == nil || s.prReader == nil || s.checkCoverageReader == nil || s.protectionReader == nil || s.serverCheckTargetReader == nil {
		return result, domain.ErrUnsupported
	}
	accepted, err := s.ReadValidatedResult(ctx, id, actor)
	if err != nil {
		return result, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		prior, _, err := readPRMerge(ctx, tx, id)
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
		approval, _, err := readAcceptance(ctx, tx, id)
		if err != nil {
			return err
		}
		result = domain.PRMergeRecord{EffectID: domain.EffectID(mergeRequestKey(id)), RunID: id, Actor: actor, Command: c, Approval: approval, Status: "pending", CreatedAt: s.now().UnixMilli()}
		if !mergeApprovalMatches(result) || !result.Request().Valid() || approval.Policy.Command.Definition.RequestedBaselineMode != "enforced" || !reflect.DeepEqual(accepted.Candidate, approval.Candidate) {
			return domain.ErrConflict
		}
		allowed, err := s.mergeAuthority(ctx, tx, result)
		if err != nil {
			return err
		}
		if !allowed {
			return domain.ErrConflict
		}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: result.EffectID, RunID: id, Kind: "merge_pr", Key: mergeRequestKey(id), State: "pending", Payload: string(raw), CreatedAt: result.CreatedAt}); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "merge.requested", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	})
	if err != nil {
		return domain.PRMergeRecord{}, err
	}
	return result, nil
}
func savePRMerge(ctx context.Context, tx ports.StateTx, e domain.Effect, r domain.PRMergeRecord, now int64) error {
	from := e.State
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	e.State, e.Payload = r.Status, string(raw)
	if err := tx.WriteManagedEffect(ctx, e, from); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "merge." + r.Status, EntityID: string(e.ID), Payload: string(raw), CreatedAt: now})
}
func (s *Service) CancelPRMerge(ctx context.Context, id domain.RunID, actor string, version int64) (domain.PRMergeRecord, error) {
	var result domain.PRMergeRecord
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		if run.Version != version {
			return domain.ErrConflict
		}
		r, e, err := readPRMerge(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.Status == "cancelled" {
			result = r
			return nil
		}
		if r.Status != "pending" {
			return domain.ErrConflict
		}
		r.Status = "cancelled"
		result = r
		return savePRMerge(ctx, tx, e, r, s.now().UnixMilli())
	})
	return result, err
}

// Publication evidence keeps its original version. A new merge approval uses
// the current version without rewriting that historical publication.
func (s *Service) mergeAuthority(ctx context.Context, tx ports.StateTx, r domain.PRMergeRecord) (bool, error) {
	approval := r.Approval
	approval.Command.ExpectedRunVersion = r.Command.ExpectedRunVersion
	return s.acceptanceAuthority(ctx, tx, approval)
}
