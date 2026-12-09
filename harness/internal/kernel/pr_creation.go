package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
)

func WithPRManagement(provider ports.PRManagement) Option {
	return func(s *Service) { s.prManagement = provider; s.prReader = provider }
}
func prCreationKey(id domain.RunID) string { return "create_pr:" + string(id) }
func readPRCreation(ctx context.Context, tx ports.StateTx, id domain.RunID) (domain.PRCreation, domain.Effect, error) {
	var r domain.PRCreation
	e, err := tx.ReadRemoteActionEffect(ctx, id, "create_pr")
	if err != nil {
		return r, e, err
	}
	if err := domain.DecodeStrict([]byte(e.Payload), &r); err != nil {
		return r, e, err
	}
	if e.Kind != "create_pr" || e.RunID != id || r.RunID != id || r.EffectID != e.ID || r.Status != e.State || r.Command.Validate() != nil || !r.DraftRequest().Valid() || r.Candidate.Target.Commit == nil || r.Candidate.Target.Commit.OID != r.Command.CandidateOID || r.ReceiptID == "" {
		return r, e, domain.ErrConflict
	}
	return r, e, nil
}
func (s *Service) ReadPRCreation(ctx context.Context, id domain.RunID, actor string) (domain.PRCreation, error) {
	var result domain.PRCreation
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		result, _, err = readPRCreation(ctx, tx, id)
		return err
	})
	return result, err
}
func (s *Service) RequestPRCreation(ctx context.Context, id domain.RunID, actor string, c domain.PRCreateCommand) (domain.PRCreation, error) {
	var result domain.PRCreation
	if err := c.Validate(); err != nil {
		return result, err
	}
	prior, err := s.ReadPRCreation(ctx, id, actor)
	if err == nil {
		if prior.Command != c {
			return result, domain.ErrConflict
		}
		return prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if s.prManagement == nil {
		return result, domain.ErrUnsupported
	}
	accepted, err := s.ReadValidatedResult(ctx, id, actor)
	if err != nil {
		return result, err
	}
	if accepted.Candidate.Target.Commit.OID != c.CandidateOID {
		return result, domain.ErrConflict
	}
	receipt, err := newID()
	if err != nil {
		return result, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		prior, _, err := readPRCreation(ctx, tx, id)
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
		result, err = s.preparePRCreation(ctx, tx, id, actor, c, accepted, receipt)
		if err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: result.EffectID, RunID: id, Kind: "create_pr", Key: prCreationKey(id), State: "pending", Payload: string(raw), CreatedAt: result.CreatedAt}); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "pr.create_requested", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	})
	if err != nil {
		return domain.PRCreation{}, err
	}
	return result, nil
}
func (s *Service) preparePRCreation(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.PRCreateCommand, accepted ValidatedResult, receipt string) (domain.PRCreation, error) {
	var result domain.PRCreation
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return result, err
	}
	project, err := tx.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return result, err
	}
	repository, err := tx.ReadPRRepository(ctx, project.ID, c.RemoteID)
	if err != nil {
		return result, err
	}
	if actor == "" || run.Request.Actor != actor || project.Owner != actor || repository.Owner != actor {
		return result, domain.ErrUnauthorized
	}
	if !remoteActionState(run) || run.CancelRequested || run.Version != c.ExpectedRunVersion {
		return result, domain.ErrConflict
	}
	if _, err := tx.ReadPRLink(ctx, id); err == nil {
		return result, domain.ErrConflict
	} else if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	candidate, err := tx.ReadCandidate(ctx, accepted.Candidate.StepID)
	if err != nil {
		return result, err
	}
	if !reflect.DeepEqual(candidate, accepted.Candidate) || candidate.PlanRevision != run.PlanRevision {
		return result, domain.ErrConflict
	}
	result = domain.PRCreation{EffectID: domain.EffectID(prCreationKey(id)), RunID: id, Actor: actor, Command: c, Repository: repository, Project: project, PlanRevision: run.PlanRevision, Candidate: candidate, BatchID: accepted.Verification.ID, ContractHash: accepted.Verification.ContractHash, Status: "pending", ReceiptID: "pr-create:" + receipt, CreatedAt: s.now().UnixMilli()}
	if !result.DraftRequest().Valid() {
		return domain.PRCreation{}, domain.ErrConflict
	}
	return result, nil
}
func savePRCreation(ctx context.Context, tx ports.StateTx, e domain.Effect, r domain.PRCreation, now int64) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	from := e.State
	e.State = r.Status
	e.Payload = string(raw)
	if err := tx.WriteManagedEffect(ctx, e, from); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "pr.create_" + r.Status, EntityID: string(e.ID), Payload: string(raw), CreatedAt: now})
}
func (s *Service) CancelPRCreation(ctx context.Context, id domain.RunID, actor string, version int64) (domain.PRCreation, error) {
	var result domain.PRCreation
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
		current, e, err := readPRCreation(ctx, tx, id)
		if err != nil {
			return err
		}
		if current.Status == "cancelled" {
			result = current
			return nil
		}
		if current.Status != "pending" {
			return domain.ErrConflict
		}
		current.Status = "cancelled"
		result = current
		return savePRCreation(ctx, tx, e, current, s.now().UnixMilli())
	})
	return result, err
}
