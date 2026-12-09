package kernel

import (
	"context"
	"crypto/rand"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
)

func (s *Service) RemoteRetryHistory(ctx context.Context, id domain.RunID, actor string) ([]domain.RemoteRetryReceipt, error) {
	var result []domain.RemoteRetryReceipt
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		r, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || r.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		result, err = tx.RemoteRetries(ctx, id)
		return err
	})
	return result, err
}

type remoteRetryState struct {
	run    domain.Run
	effect domain.Effect
	count  int
	prior  *domain.RemoteRetryReceipt
}

func remoteRetryBasis(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.RemoteRetryCommand) (remoteRetryState, error) {
	var x remoteRetryState
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return x, err
	}
	if actor == "" || run.Request.Actor != actor {
		return x, domain.ErrUnauthorized
	}
	x.run = run
	history, err := tx.RemoteRetries(ctx, id)
	if err != nil {
		return x, err
	}
	for _, receipt := range history {
		if receipt.Command.Kind != c.Kind {
			continue
		}
		x.count++
		if receipt.Command.CommandID == c.CommandID {
			if receipt.Actor != actor || receipt.Command != c {
				return x, domain.ErrConflict
			}
			x.prior = &receipt
			return x, nil
		}
	}
	if run.Version != c.ExpectedRunVersion || run.CancelRequested {
		return x, domain.ErrConflict
	}
	x.effect, err = tx.ReadRemoteActionEffect(ctx, id, c.Kind)
	if err != nil {
		return x, err
	}
	if x.effect.RunID != id || x.effect.Kind != c.Kind || x.effect.ID != c.PreviousEffectID || x.effect.State != "failed" {
		return x, domain.ErrConflict
	}
	if x.count >= 2 {
		return x, domain.ErrRecoveryExhausted
	}
	return x, nil
}

// RetryRemoteAction is a new explicit approval for the same frozen action, not
// a network retry. Old effects remain immutable; all normal dispatch checks run.
func (s *Service) RetryRemoteAction(ctx context.Context, id domain.RunID, actor string, c domain.RemoteRetryCommand) (domain.RemoteRetryReceipt, error) {
	var result domain.RemoteRetryReceipt
	if !c.Valid() {
		return result, domain.ErrInvalidRequest
	}
	if err := s.AuthorizeOperator(actor); err != nil {
		return result, err
	}
	var x remoteRetryState
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		x, err = remoteRetryBasis(ctx, tx, id, actor, c)
		return err
	})
	if err != nil {
		return result, err
	}
	if x.prior != nil {
		return *x.prior, nil
	}
	accepted, err := s.ReadValidatedResult(ctx, id, actor)
	if err != nil {
		return result, err
	}
	if accepted.Candidate.Target.Commit.OID != c.CandidateOID {
		return result, domain.ErrConflict
	}
	effectID := domain.EffectID(c.Kind + ":" + string(id) + ":retry:" + rand.Text())
	result = domain.RemoteRetryReceipt{RunID: id, Actor: actor, Command: c, EffectID: effectID, Attempt: x.count + 2, CreatedAt: s.now().UnixMilli()}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		return s.activateRemoteRetry(ctx, tx, id, actor, c, x, effectID, accepted, &result)
	})
	return result, err
}
func (s *Service) newRemoteRetryPayload(ctx context.Context, tx ports.StateTx, r domain.RemoteRetryReceipt, accepted ValidatedResult) ([]byte, error) {
	switch r.Command.Kind {
	case "git_sync":
		return s.retrySyncPayload(ctx, tx, r, accepted)
	case "create_pr":
		return s.retryPRPayload(ctx, tx, r, accepted)
	case "publish_acceptance":
		return s.retryAcceptancePayload(ctx, tx, r, accepted)
	case "merge_pr":
		return s.retryMergePayload(ctx, tx, r, accepted)
	default:
		return nil, domain.ErrUnsupported
	}
}
func (s *Service) retrySyncPayload(ctx context.Context, tx ports.StateTx, r domain.RemoteRetryReceipt, accepted ValidatedResult) ([]byte, error) {
	old, _, err := readSync(ctx, tx, r.RunID)
	if err != nil {
		return nil, err
	}
	if old.Actor != r.Actor || !reflect.DeepEqual(old.Candidate, accepted.Candidate) || old.Command.CommandID == r.Command.CommandID {
		return nil, domain.ErrConflict
	}
	c := old.Command
	c.CommandID, c.ExpectedRunVersion, c.Reason = r.Command.CommandID, r.Command.ExpectedRunVersion, r.Command.Reason
	next, err := s.prepareSync(ctx, tx, r.RunID, r.Actor, c, accepted)
	if err != nil {
		return nil, err
	}
	if next.Remote != old.Remote || next.TargetRef != old.TargetRef {
		return nil, domain.ErrConflict
	}
	next.EffectID, next.CreatedAt = r.EffectID, r.CreatedAt
	return domain.EncodeStrict(next)
}
func (s *Service) retryPRPayload(ctx context.Context, tx ports.StateTx, r domain.RemoteRetryReceipt, accepted ValidatedResult) ([]byte, error) {
	if s.prManagement == nil {
		return nil, domain.ErrUnsupported
	}
	old, _, err := readPRCreation(ctx, tx, r.RunID)
	if err != nil {
		return nil, err
	}
	if old.Actor != r.Actor || !reflect.DeepEqual(old.Candidate, accepted.Candidate) || old.Command.CommandID == r.Command.CommandID {
		return nil, domain.ErrConflict
	}
	c := old.Command
	c.CommandID, c.ExpectedRunVersion, c.Reason = r.Command.CommandID, r.Command.ExpectedRunVersion, r.Command.Reason
	next, err := s.preparePRCreation(ctx, tx, r.RunID, r.Actor, c, accepted, rand.Text())
	if err != nil {
		return nil, err
	}
	if next.Repository != old.Repository {
		return nil, domain.ErrConflict
	}
	next.EffectID, next.CreatedAt = r.EffectID, r.CreatedAt
	return domain.EncodeStrict(next)
}
func (s *Service) retryAcceptancePayload(ctx context.Context, tx ports.StateTx, r domain.RemoteRetryReceipt, accepted ValidatedResult) ([]byte, error) {
	if s.acceptancePublisher == nil || s.integrationInspector == nil {
		return nil, domain.ErrUnsupported
	}
	old, _, err := readAcceptance(ctx, tx, r.RunID)
	if err != nil {
		return nil, err
	}
	if old.Actor != r.Actor || !reflect.DeepEqual(old.Candidate, accepted.Candidate) || old.Command.CommandID == r.Command.CommandID {
		return nil, domain.ErrConflict
	}
	c := old.Command
	c.CommandID, c.ExpectedRunVersion, c.Reason = r.Command.CommandID, r.Command.ExpectedRunVersion, r.Command.Reason
	next := domain.AcceptancePublication{EffectID: r.EffectID, RunID: r.RunID, Actor: r.Actor, Command: c, Policy: old.Policy, Link: old.Link, Candidate: old.Candidate, BatchID: old.BatchID, ContractHash: old.ContractHash, PlanRevision: old.PlanRevision, ExternalID: "harness-acceptance:" + rand.Text(), Status: "pending", CreatedAt: r.CreatedAt}
	allowed, err := s.acceptanceAuthority(ctx, tx, next)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, domain.ErrConflict
	}
	return domain.EncodeStrict(next)
}
func (s *Service) retryMergePayload(ctx context.Context, tx ports.StateTx, r domain.RemoteRetryReceipt, accepted ValidatedResult) ([]byte, error) {
	if s.prMerger == nil || s.remoteCommitReader == nil || s.integrationInspector == nil || s.prReader == nil || s.checkCoverageReader == nil || s.protectionReader == nil || s.serverCheckTargetReader == nil {
		return nil, domain.ErrUnsupported
	}
	old, _, err := readPRMerge(ctx, tx, r.RunID)
	if err != nil {
		return nil, err
	}
	if old.Actor != r.Actor || !reflect.DeepEqual(old.Approval.Candidate, accepted.Candidate) || old.Command.CommandID == r.Command.CommandID {
		return nil, domain.ErrConflict
	}
	c := old.Command
	c.CommandID, c.ExpectedRunVersion, c.Reason = r.Command.CommandID, r.Command.ExpectedRunVersion, r.Command.Reason
	next := domain.PRMergeRecord{EffectID: r.EffectID, RunID: r.RunID, Actor: r.Actor, Command: c, Approval: old.Approval, Status: "pending", CreatedAt: r.CreatedAt}
	allowed, err := s.mergeAuthority(ctx, tx, next)
	if err != nil {
		return nil, err
	}
	if !allowed || !mergeApprovalMatches(next) {
		return nil, domain.ErrConflict
	}
	return domain.EncodeStrict(next)
}

func (s *Service) activateRemoteRetry(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.RemoteRetryCommand, x remoteRetryState, effectID domain.EffectID, accepted ValidatedResult, result *domain.RemoteRetryReceipt) error {
	current, err := remoteRetryBasis(ctx, tx, id, actor, c)
	if err != nil {
		return err
	}
	if current.prior != nil {
		*result = *current.prior
		return nil
	}
	if !reflect.DeepEqual(current, x) {
		return domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, accepted.Candidate.StepID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(candidate, accepted.Candidate) {
		return domain.ErrConflict
	}
	payload, err := s.newRemoteRetryPayload(ctx, tx, *result, accepted)
	if err != nil {
		return err
	}
	if err := tx.InsertEffect(ctx, domain.Effect{ID: effectID, RunID: id, Kind: c.Kind, Key: string(effectID), State: "pending", Payload: string(payload), CreatedAt: result.CreatedAt}); err != nil {
		return err
	}
	if err := tx.InsertRemoteRetry(ctx, *result); err != nil {
		return err
	}
	raw, err := domain.EncodeStrict(result)
	if err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "remote.retry_approved", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
}
