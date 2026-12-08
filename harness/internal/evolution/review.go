package evolution

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// reviewBasis returns the immutable receipt on replay, even after another review.
// The current cause is read separately; a replay cannot restore an old verdict.
func reviewBasis(ctx context.Context, tx ports.StateTx, actor, id string, c domain.FindingReviewCommand) (domain.EvolutionFinding, *domain.FindingReview, error) {
	f, err := readOwnedFinding(ctx, tx, actor, id)
	if err != nil {
		return f, nil, err
	}
	prior, err := tx.ReadFindingReview(ctx, id, c.CommandID)
	if err == nil {
		if prior.Actor != actor || !reflect.DeepEqual(prior.Command, c) {
			return f, nil, domain.ErrConflict
		}
		return f, &prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return f, nil, err
	}
	if f.Version != c.ExpectedVersion {
		return f, nil, domain.ErrConflict
	}
	return f, nil, nil
}

func (s *Service) ReviewFinding(ctx context.Context, actor, id string, c domain.FindingReviewCommand) (domain.FindingReview, error) {
	if err := c.Validate(); err != nil {
		return domain.FindingReview{}, err
	}
	var prior *domain.FindingReview
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		_, prior, err = reviewBasis(ctx, tx, actor, id, c)
		return err
	})
	if err != nil {
		return domain.FindingReview{}, err
	}
	if prior != nil {
		return *prior, nil
	}
	// Only artifact presence/integrity is mechanically verified. The authenticated
	// owner's reason is the causal judgment; model text is never that authority.
	for _, ref := range c.Evidence {
		if s.evidence == nil {
			return domain.FindingReview{}, domain.ErrEvidenceUnavailable
		}
		if err := s.evidence.Verify(ctx, ref); err != nil {
			return domain.FindingReview{}, errors.Join(domain.ErrEvidenceUnavailable, err)
		}
	}
	var result domain.FindingReview
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		f, prior, err := reviewBasis(ctx, tx, actor, id, c)
		if err != nil {
			return err
		}
		if prior != nil {
			result = *prior
			return nil
		}
		if err := holdSkillReviewAtBoundary(ctx, tx, f, c); err != nil {
			return err
		}
		for _, ref := range c.Evidence {
			if err := tx.PutArtifact(ctx, ref); err != nil {
				return err
			}
		}
		f.Version++
		f.Status, f.ConfirmedCause, f.Hypotheses = c.Disposition, c.Cause, c.Hypotheses
		f.Severity, f.AffectedScope, f.LastReviewID = c.Severity, c.AffectedScope, c.CommandID
		result = domain.FindingReview{FindingID: id, Actor: actor, Command: c, Result: f, CreatedAt: time.Now().UTC().UnixMilli()}
		if err := tx.CASEvolutionFinding(ctx, f, c.ExpectedVersion); err != nil {
			return err
		}
		if err := tx.InsertFindingReview(ctx, result); err != nil {
			return err
		}
		return findingEvent(ctx, tx, f, "evolution.finding_reviewed", id+":"+c.CommandID)
	})
	if err != nil {
		return domain.FindingReview{}, err
	}
	return result, nil
}

func (s *Service) FindingHistory(ctx context.Context, actor, id string, after int64) (domain.FindingHistory, error) {
	var result domain.FindingHistory
	if after < 0 {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		f, err := readOwnedFinding(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		reviews, err := tx.FindingReviewPage(ctx, id, after)
		if err != nil {
			return err
		}
		result = domain.FindingHistory{Finding: f, Reviews: reviews, NextVersion: after}
		if len(reviews) > 0 {
			result.NextVersion = reviews[len(reviews)-1].Result.Version
		}
		return nil
	})
	if err != nil {
		return domain.FindingHistory{}, err
	}
	return result, nil
}
