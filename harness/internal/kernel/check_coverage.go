package kernel

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithCheckCoverageReader(reader ports.CurrentCheckReader) Option {
	return func(s *Service) { s.checkCoverageReader = reader }
}
func (s *Service) ReadRequiredCheckObservation(ctx context.Context, id domain.RunID, actor, command string) (domain.CheckCoverageReceipt, error) {
	var r domain.CheckCoverageReceipt
	if strings.TrimSpace(command) == "" || len(command) > 256 {
		return r, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || actor != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		r, err = tx.ReadCheckCoverage(ctx, id, command)
		return err
	})
	return r, err
}

// ObserveRequiredChecks records a bounded read of declared head checks. It does
// not publish, merge, promote a Run or infer the server's effective requirements.
func (s *Service) ObserveRequiredChecks(ctx context.Context, id domain.RunID, actor string, command domain.CheckCoverageCommand) (domain.CheckCoverageReceipt, error) {
	return s.observeCheckCoverage(ctx, id, actor, command, false)
}

func (s *Service) observeCheckCoverage(ctx context.Context, id domain.RunID, actor string, command domain.CheckCoverageCommand, server bool) (domain.CheckCoverageReceipt, error) {
	var result domain.CheckCoverageReceipt
	if !server && command.TestMergeOID != "" {
		return result, domain.ErrInvalidRequest
	}
	scope := "policy_head_checks"
	if server {
		if !s.operators[actor] {
			return result, domain.ErrUnauthorized
		}
		scope = "policy_and_server_status_checks"
	}
	if err := command.Validate(); err != nil {
		return result, err
	}
	prior, err := s.ReadRequiredCheckObservation(ctx, id, actor, command.CommandID)
	if err == nil {
		if prior.Command != command || prior.Scope != scope {
			return result, domain.ErrConflict
		}
		return prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if s.checkCoverageReader == nil || s.prReader == nil {
		return result, domain.ErrUnsupported
	}
	if server && (s.protectionReader == nil || s.serverCheckTargetReader == nil) {
		return result, domain.ErrUnsupported
	}
	accepted, err := s.ReadValidatedResult(ctx, id, actor)
	if err != nil {
		return result, err
	}
	result, err = s.prepareCheckCoverage(ctx, id, actor, command, accepted)
	if err != nil {
		return domain.CheckCoverageReceipt{}, err
	}
	result.Scope = scope
	if server && result.Policy.Command.Definition.RequestedBaselineMode != "enforced" {
		return domain.CheckCoverageReceipt{}, domain.ErrUnsupported
	}
	limit := 30 * time.Second
	if server {
		limit = 60 * time.Second
	}
	bounded, cancel := context.WithTimeout(ctx, limit)
	if server {
		s.collectServerChecks(bounded, &result)
	} else {
		s.collectCheckCoverage(bounded, &result)
	}
	cancel()
	result.CompletedAt = s.now().UnixMilli()
	return s.saveCheckCoverage(ctx, result)
}

func (s *Service) saveCheckCoverage(ctx context.Context, result domain.CheckCoverageReceipt) (domain.CheckCoverageReceipt, error) {
	id, actor, command, scope := result.RunID, result.Actor, result.Command, result.Scope
	save, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer done()
	err := s.store.Transact(save, func(tx ports.StateTx) error {
		saved, err := tx.ReadCheckCoverage(save, id, command.CommandID)
		if err == nil {
			if saved.Actor != actor || saved.Command != command || saved.Scope != scope {
				return domain.ErrConflict
			}
			result = saved
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		current, err := checkCoverageBasisCurrent(save, tx, result)
		if err != nil {
			return err
		}
		if !current {
			result.BasisCurrent = false
			result.FailureCode = "basis_changed"
		}
		result.RequirementsSatisfied = result.Satisfied()
		result.Sequence, err = tx.InsertCheckCoverage(save, result)
		if err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		return tx.AppendEvent(save, domain.Event{RunID: id, Kind: "checks.observed", EntityID: command.CommandID, Payload: string(raw), CreatedAt: result.CompletedAt})
	})
	if err != nil {
		return domain.CheckCoverageReceipt{}, err
	}
	return result, nil
}

func (s *Service) prepareCheckCoverage(ctx context.Context, id domain.RunID, actor string, c domain.CheckCoverageCommand, accepted ValidatedResult) (domain.CheckCoverageReceipt, error) {
	r := domain.CheckCoverageReceipt{Scope: "policy_head_checks", RunID: id, Actor: actor, Command: c, StartedAt: s.now().UnixMilli(), Entries: []domain.CheckCoverageEntry{}}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		r.Link, err = tx.ReadPRLink(ctx, id)
		if err != nil {
			return err
		}
		r.Policy, err = tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: run.Request.ProjectID, RemoteID: c.RemoteID})
		if err != nil {
			return err
		}
		if !r.Policy.Valid() || r.Policy.Revision != c.PolicyRevision || r.Policy.Hash != c.PolicyHash || r.Link.Candidate.Target.Kind != domain.TargetCommit || r.Link.Candidate.Target.Commit == nil || r.Link.Candidate.Target.Commit.OID != c.CandidateOID || !reflect.DeepEqual(r.Link.Candidate, accepted.Candidate) || r.Link.BatchID != accepted.Verification.ID || r.Link.ContractHash != accepted.Verification.ContractHash {
			return domain.ErrConflict
		}
		current, err := checkCoverageBasisCurrent(ctx, tx, r)
		if err != nil {
			return err
		}
		if !current {
			return domain.ErrConflict
		}
		publication, _, err := readAcceptance(ctx, tx, id)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil && publication.Status == "succeeded" && publication.Command.CandidateOID == c.CandidateOID && publication.Command.BaseOID == c.BaseOID && publication.Command.PolicyRevision == c.PolicyRevision && publication.Command.PolicyHash == c.PolicyHash && reflect.DeepEqual(publication.Link, r.Link) && acceptancePublicationMatches(publication, publication.Result) {
			r.AcceptanceTargetOID = publication.TargetOID()
			r.AcceptanceCheckID = publication.Result.CheckID
			r.AcceptanceExternalID = publication.ExternalID
		}
		return nil
	})
	return r, err
}
func checkCoverageBasisCurrent(ctx context.Context, tx ports.StateTx, r domain.CheckCoverageReceipt) (bool, error) {
	run, err := tx.ReadRun(ctx, r.RunID)
	if err != nil {
		return false, err
	}
	policy, err := tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: run.Request.ProjectID, RemoteID: r.Command.RemoteID})
	if err != nil {
		return false, err
	}
	link, err := tx.ReadPRLink(ctx, r.RunID)
	if err != nil {
		return false, err
	}
	project, err := tx.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return false, err
	}
	return run.Status == domain.RunDone && !run.CancelRequested && run.Request.Actor == r.Actor && run.Version == r.Command.ExpectedRunVersion && run.PlanRevision == r.Link.PlanRevision && run.Request.ProjectID == r.Policy.Project.ID && run.Request.RepoID == r.Policy.Project.RepoID && project == r.Policy.Project && r.Policy.Owner == r.Actor && r.Link.Actor == r.Actor && r.Link.RunID == r.RunID && r.Policy.Repository == r.Link.Repository && reflect.DeepEqual(policy, r.Policy) && reflect.DeepEqual(link, r.Link), nil
}
func (s *Service) collectCheckCoverage(ctx context.Context, r *domain.CheckCoverageReceipt) {
	before, err := s.prReader.ReadPR(ctx, domain.PRReadRequest{Repository: r.Link.Repository.Registration.Repository, Number: r.Link.PRNumber})
	if before.Valid() {
		r.PRBefore = &before
	}
	ready := err == nil && coveragePRMatches(*r, before)
	if !ready {
		r.FailureCode = "pr_unconfirmed"
	}
	for _, check := range r.Policy.Command.Definition.RequiredChecks {
		entry := domain.CheckCoverageEntry{Check: check}
		if !ready {
			entry.FailureCode = "pr_unconfirmed"
		} else {
			observation, readErr := s.checkCoverageReader.ReadCurrentCheck(ctx, domain.CurrentCheckRequest{Repository: r.Link.Repository.Registration.Repository, HeadOID: r.Command.CandidateOID, Check: check})
			if observation != nil && observation.Valid() {
				entry.Observation = observation
			}
			if readErr != nil {
				entry.FailureCode = "check_unavailable"
			} else if observation != nil && !observation.Valid() {
				entry.FailureCode = "invalid_check"
			}
		}
		entry.Status = r.EntryStatus(entry)
		r.Entries = append(r.Entries, entry)
	}
	if !ready {
		return
	}
	after, err := s.prReader.ReadPR(ctx, domain.PRReadRequest{Repository: r.Link.Repository.Registration.Repository, Number: r.Link.PRNumber})
	if after.Valid() {
		r.PRAfter = &after
	}
	r.BasisCurrent = err == nil && coveragePRMatches(*r, after)
	if !r.BasisCurrent {
		r.FailureCode = "pr_changed_or_unavailable"
	}
}
func coveragePRMatches(r domain.CheckCoverageReceipt, o domain.PRObservation) bool {
	return o.Valid() && o.Repository == r.Link.Repository.Registration.Repository && o.ID == r.Link.PRID && o.Number == r.Link.PRNumber && o.State == domain.PROpen && o.HeadRepositoryID == o.Repository.ID && o.HeadRef == "codex/"+string(r.RunID) && o.HeadOID == r.Command.CandidateOID && o.BaseOID == r.Command.BaseOID && o.BaseRef == strings.TrimPrefix(r.Link.Repository.Remote.Registration.StableRef, "refs/heads/")
}
