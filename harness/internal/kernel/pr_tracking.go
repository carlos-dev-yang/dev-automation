package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"strings"
	"time"
)

type prReadBasis struct {
	run        domain.Run
	repository domain.PRRepositoryRecord
	link       *domain.PRLink
	receipt    *domain.PRObservationReceipt
}

func preparePRRead(ctx context.Context, tx ports.StateTx, id domain.RunID, actor string, c domain.PRObserveCommand) (prReadBasis, error) {
	var b prReadBasis
	run, err := tx.ReadRun(ctx, id)
	if err != nil {
		return b, err
	}
	if actor == "" || run.Request.Actor != actor {
		return b, domain.ErrUnauthorized
	}
	b.run = run
	prior, err := tx.ReadPRObservation(ctx, id, c.CommandID)
	if err == nil {
		if prior.Actor != actor || prior.Command != c {
			return b, domain.ErrConflict
		}
		b.receipt = &prior
		return b, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return b, err
	}
	if run.Version != c.ExpectedRunVersion {
		return b, domain.ErrConflict
	}
	b.repository, err = tx.ReadPRRepository(ctx, run.Request.ProjectID, c.RemoteID)
	if err != nil {
		return b, err
	}
	if b.repository.Owner != actor {
		return b, domain.ErrUnauthorized
	}
	link, err := tx.ReadPRLink(ctx, id)
	if err == nil {
		if link.Actor != actor || link.Repository != b.repository || link.PRNumber != c.Number || link.PlanRevision != run.PlanRevision {
			return b, domain.ErrConflict
		}
		b.link = &link
		return b, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return b, err
	}
	if run.Status != domain.RunDone || run.CancelRequested {
		return b, domain.ErrConflict
	}
	return b, requireUnclaimedPRLink(ctx, tx, id)
}

// ObservePR records one explicitly requested read. It never publishes, merges,
// retries a write or changes a completed goal. An optional exact merge proof
// schedules the existing preservation/cleanup path; a PR flag alone cannot.
func (s *Service) ObservePR(ctx context.Context, id domain.RunID, actor string, c domain.PRObserveCommand) (domain.PRObservationReceipt, error) {
	var result domain.PRObservationReceipt
	if err := c.Validate(); err != nil {
		return result, err
	}
	var basis prReadBasis
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		basis, err = preparePRRead(ctx, tx, id, actor, c)
		return err
	})
	if err != nil {
		return result, err
	}
	if basis.receipt != nil {
		return *basis.receipt, nil
	}
	if s.prReader == nil {
		return result, domain.ErrUnsupported
	}
	var accepted ValidatedResult
	if basis.link == nil {
		accepted, err = s.ReadValidatedResult(ctx, id, actor)
		if err != nil {
			return result, err
		}
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	observation, err := s.prReader.ReadPR(bounded, domain.PRReadRequest{Repository: basis.repository.Registration.Repository, Number: c.Number})
	if err != nil {
		return result, err
	}
	if !observation.Valid() || observation.Repository != basis.repository.Registration.Repository || observation.Number != c.Number {
		return result, domain.ErrEvidenceUnavailable
	}
	merge := s.observeRemoteMerge(bounded, basis, observation, accepted)
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := preparePRRead(ctx, tx, id, actor, c)
		if err != nil {
			return err
		}
		if current.receipt != nil {
			result = *current.receipt
			return nil
		}
		if current.repository != basis.repository {
			return domain.ErrConflict
		}
		link := current.link
		if link == nil {
			created, err := s.bindObservedPR(ctx, tx, current, accepted, observation)
			if err != nil {
				return err
			}
			if err := tx.InsertPRLink(ctx, created); err != nil {
				return err
			}
			link = &created
		}
		if link.PRID != observation.ID {
			return domain.ErrConflict
		}
		result = domain.PRObservationReceipt{Merge: merge, RunID: id, Actor: actor, Command: c, Observation: observation,
			HeadMatchesCandidate: prHeadMatches(*link, observation), BaseMatchesTarget: prBaseMatches(*link, observation)}
		if err := s.recordRemoteMerge(ctx, tx, &result, *link); err != nil {
			return err
		}
		result.Sequence, err = tx.InsertPRObservation(ctx, result)
		if err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "pr.observed", EntityID: c.CommandID, Payload: observation.ID, CreatedAt: s.now().UnixMilli()})
	})
	if err != nil {
		return domain.PRObservationReceipt{}, err
	}
	return result, nil
}
func (s *Service) bindObservedPR(ctx context.Context, tx ports.StateTx, b prReadBasis, accepted ValidatedResult, o domain.PRObservation) (domain.PRLink, error) {
	var result domain.PRLink
	if accepted.RunID != b.run.ID || accepted.Candidate.Target.Commit == nil || accepted.Candidate.PlanRevision != b.run.PlanRevision {
		return result, domain.ErrConflict
	}
	candidate, err := tx.ReadCandidate(ctx, accepted.Candidate.StepID)
	if err != nil {
		return result, err
	}
	if !reflect.DeepEqual(candidate, accepted.Candidate) {
		return result, domain.ErrConflict
	}
	result = prospectivePRLink(b, accepted, o, s.now().UnixMilli())
	if !prHeadMatches(result, o) || !prBaseMatches(result, o) {
		return domain.PRLink{}, domain.ErrConflict
	}
	return result, nil
}
func prHeadMatches(link domain.PRLink, o domain.PRObservation) bool {
	return link.Candidate.Target.Commit != nil && o.HeadOID == link.Candidate.Target.Commit.OID && o.HeadRepositoryID == link.Repository.Registration.Repository.ID && o.HeadRef == "codex/"+string(link.RunID)
}
func prBaseMatches(link domain.PRLink, o domain.PRObservation) bool {
	return "refs/heads/"+o.BaseRef == link.Repository.Remote.Registration.StableRef && strings.HasPrefix(link.Repository.Remote.Registration.StableRef, "refs/heads/")
}
func (s *Service) PRHistory(ctx context.Context, id domain.RunID, actor string, after int64) (domain.PRHistory, error) {
	var result domain.PRHistory
	if after < 0 {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		result.Link, err = tx.ReadPRLink(ctx, id)
		if err != nil {
			return err
		}
		if result.Link.Actor != actor {
			return domain.ErrUnauthorized
		}
		result.Observations, err = tx.PRObservationPage(ctx, id, after)
		if err != nil {
			return err
		}
		result.NextSequence = after
		if len(result.Observations) > 0 {
			result.NextSequence = result.Observations[len(result.Observations)-1].Sequence
		}
		return nil
	})
	return result, err
}

// A durable create intent owns the first-link slot until it is known not to
// dispatch. This runs both before the read and in the final binding transaction.
func requireUnclaimedPRLink(ctx context.Context, tx ports.StateTx, id domain.RunID) error {
	creation, _, err := readPRCreation(ctx, tx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if creation.Status == "failed" || creation.Status == "cancelled" {
		return nil
	}
	return domain.ErrConflict
}
