package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func localIntegrationKey(id domain.RunID) string { return "local_integrate:" + string(id) }
func readLocalIntegration(ctx context.Context, tx ports.StateTx, id domain.RunID) (domain.LocalIntegration, domain.Effect, error) {
	var r domain.LocalIntegration
	e, err := tx.ReadEffectByKey(ctx, localIntegrationKey(id))
	if err != nil {
		return r, e, err
	}
	if err := domain.DecodeStrict([]byte(e.Payload), &r); err != nil {
		return r, e, err
	}
	if e.Kind != "local_integrate" || e.RunID != id || e.ID != r.EffectID || r.RunID != id || r.Status != e.State || r.PolicyVersion != "local-ff-v1" {
		return r, e, domain.ErrConflict
	}
	return r, e, nil
}
func (s *Service) ReadLocalIntegration(ctx context.Context, id domain.RunID, actor string) (domain.LocalIntegration, error) {
	var result domain.LocalIntegration
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		result, _, err = readLocalIntegration(ctx, tx, id)
		return err
	})
	return result, err
}
func (s *Service) RequestLocalIntegration(ctx context.Context, id domain.RunID, actor string, c domain.LocalIntegrationCommand) (domain.LocalIntegration, error) {
	var result domain.LocalIntegration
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
	// Improvement acceptance is not publication. In particular, an official
	// skill amendment must not skip its PR/human review through local FF.
	if run.Improvement != nil {
		return result, domain.ErrUnsupported
	}
	prior, err := s.ReadLocalIntegration(ctx, id, actor)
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
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		prior, _, err := readLocalIntegration(ctx, tx, id)
		if err == nil {
			if prior.Command != c {
				return domain.ErrConflict
			}
			result = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		project, err := tx.ReadProject(ctx, run.Request.ProjectID)
		if err != nil {
			return err
		}
		if run.Version != c.ExpectedRunVersion || run.Status != domain.RunDone || run.CancelRequested || project.Owner != actor || project.StableRef != c.StableRef {
			return domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, accepted.Candidate.StepID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(candidate, accepted.Candidate) {
			return domain.ErrConflict
		}
		key := localIntegrationKey(id)
		result = domain.LocalIntegration{EffectID: domain.EffectID(key), RunID: id, Actor: actor, PolicyVersion: "local-ff-v1", Command: c, Project: project, PlanRevision: run.PlanRevision, Candidate: candidate, BatchID: accepted.Verification.ID, ContractHash: accepted.Verification.ContractHash, Status: "pending", CreatedAt: s.now().UTC().UnixMilli()}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: result.EffectID, RunID: id, Kind: "local_integrate", Key: key, State: "pending", Payload: string(raw), CreatedAt: result.CreatedAt}); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "integration.local_requested", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	})
	if err != nil {
		return domain.LocalIntegration{}, err
	}
	return result, nil
}

func (s *Service) CancelLocalIntegration(ctx context.Context, id domain.RunID, actor string, version int64) (domain.LocalIntegration, error) {
	var result domain.LocalIntegration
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
		current, e, err := readLocalIntegration(ctx, tx, id)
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
		raw, err := domain.EncodeStrict(current)
		if err != nil {
			return err
		}
		e.State = "cancelled"
		e.Payload = string(raw)
		if err := tx.WriteManagedEffect(ctx, e, "pending"); err != nil {
			return err
		}
		result = current
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "integration.local_cancelled", EntityID: string(e.ID), Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()})
	})
	return result, err
}
