package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithAcceptancePublisher(provider ports.AcceptancePublisher, inspector ports.CandidateIntegrationInspector) Option {
	return func(s *Service) { s.acceptancePublisher = provider; s.integrationInspector = inspector }
}
func acceptanceKey(id domain.RunID) string { return "publish_acceptance:" + string(id) }
func readAcceptance(ctx context.Context, tx ports.StateTx, id domain.RunID) (domain.AcceptancePublication, domain.Effect, error) {
	var r domain.AcceptancePublication
	e, err := tx.ReadRemoteActionEffect(ctx, id, "publish_acceptance")
	if err != nil {
		return r, e, err
	}
	if err := domain.DecodeStrict([]byte(e.Payload), &r); err != nil {
		return r, e, err
	}
	if e.Kind != "publish_acceptance" || e.RunID != id || r.RunID != id || e.ID != r.EffectID || e.State != r.Status || r.Command.Validate() != nil || !r.Policy.Valid() || !r.PublishRequest().Valid() || r.Link.RunID != id || r.Link.Actor != r.Actor || r.Policy.Owner != r.Actor || r.Policy.Revision != r.Command.PolicyRevision || r.Policy.Hash != r.Command.PolicyHash {
		return r, e, domain.ErrConflict
	}
	return r, e, nil
}
func (s *Service) ReadAcceptancePublication(ctx context.Context, id domain.RunID, actor string) (domain.AcceptancePublication, error) {
	var result domain.AcceptancePublication
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		result, _, err = readAcceptance(ctx, tx, id)
		return err
	})
	return result, err
}
func (s *Service) RequestAcceptancePublication(ctx context.Context, id domain.RunID, actor string, c domain.AcceptancePublishCommand) (domain.AcceptancePublication, error) {
	var result domain.AcceptancePublication
	if err := c.Validate(); err != nil {
		return result, err
	}
	prior, err := s.ReadAcceptancePublication(ctx, id, actor)
	if err == nil {
		if prior.Command != c {
			return result, domain.ErrConflict
		}
		return prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if s.acceptancePublisher == nil || s.integrationInspector == nil || c.TestMergeOID != "" && s.remoteCommitReader == nil {
		return result, domain.ErrUnsupported
	}
	accepted, err := s.ReadValidatedResult(ctx, id, actor)
	if err != nil {
		return result, err
	}
	if accepted.Candidate.Target.Commit.OID != c.CandidateOID {
		return result, domain.ErrConflict
	}
	marker, err := newID()
	if err != nil {
		return result, err
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		prior, _, err := readAcceptance(ctx, tx, id)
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
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		link, err := tx.ReadPRLink(ctx, id)
		if err != nil {
			return err
		}
		policy, err := tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: run.Request.ProjectID, RemoteID: c.RemoteID})
		if err != nil {
			return err
		}
		result = domain.AcceptancePublication{EffectID: domain.EffectID(acceptanceKey(id)), RunID: id, Actor: actor, Command: c, Policy: policy, Link: link, Candidate: accepted.Candidate, BatchID: accepted.Verification.ID, ContractHash: accepted.Verification.ContractHash, PlanRevision: run.PlanRevision, ExternalID: "harness-acceptance:" + marker, Status: "pending", CreatedAt: s.now().UnixMilli()}
		if !result.PublishRequest().Valid() || !acceptanceAuthorityMatches(run, link, policy, result) {
			return domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, result.Candidate.StepID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(candidate, result.Candidate) {
			return domain.ErrConflict
		}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: result.EffectID, RunID: id, Kind: "publish_acceptance", Key: acceptanceKey(id), State: "pending", Payload: string(raw), CreatedAt: result.CreatedAt}); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "acceptance.requested", EntityID: c.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	})
	if err != nil {
		return domain.AcceptancePublication{}, err
	}
	return result, nil
}
func acceptanceAuthorityMatches(run domain.Run, link domain.PRLink, policy domain.IntegrationPolicyRecord, r domain.AcceptancePublication) bool {
	return remoteActionState(run) && !run.CancelRequested && run.Request.Actor == r.Actor && run.Version == r.Command.ExpectedRunVersion && run.PlanRevision == r.PlanRevision && run.Request.ProjectID == policy.Project.ID && run.Request.RepoID == policy.Project.RepoID &&
		policy.Owner == r.Actor && policy.Revision == r.Command.PolicyRevision && policy.Hash == r.Command.PolicyHash && reflect.DeepEqual(policy, r.Policy) && policy.Repository == link.Repository &&
		link.Actor == r.Actor && link.PlanRevision == r.PlanRevision && link.BatchID == r.BatchID && link.ContractHash == r.ContractHash && reflect.DeepEqual(link, r.Link) && reflect.DeepEqual(link.Candidate, r.Candidate)
}
func (s *Service) acceptanceAuthority(ctx context.Context, tx ports.StateTx, r domain.AcceptancePublication) (bool, error) {
	run, err := tx.ReadRun(ctx, r.RunID)
	if err != nil {
		return false, err
	}
	link, err := tx.ReadPRLink(ctx, r.RunID)
	if err != nil {
		return false, err
	}
	policy, err := tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: r.Policy.Project.ID, RemoteID: r.Command.RemoteID})
	if err != nil {
		return false, err
	}
	project, err := tx.ReadProject(ctx, r.Policy.Project.ID)
	if err != nil {
		return false, err
	}
	return project == r.Policy.Project && acceptanceAuthorityMatches(run, link, policy, r), nil
}
func saveAcceptance(ctx context.Context, tx ports.StateTx, e domain.Effect, r domain.AcceptancePublication, now int64) error {
	from := e.State
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	e.State, e.Payload = r.Status, string(raw)
	if err := tx.WriteManagedEffect(ctx, e, from); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "acceptance." + r.Status, EntityID: string(e.ID), Payload: string(raw), CreatedAt: now})
}
func (s *Service) CancelAcceptancePublication(ctx context.Context, id domain.RunID, actor string, version int64) (domain.AcceptancePublication, error) {
	var result domain.AcceptancePublication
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
		r, e, err := readAcceptance(ctx, tx, id)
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
		return saveAcceptance(ctx, tx, e, r, s.now().UnixMilli())
	})
	return result, err
}
