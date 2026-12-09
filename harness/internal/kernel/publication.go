package kernel

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"path"
	"reflect"
)

func WithPublicationSources(r ports.PublicationSourceReader) Option {
	return func(s *Service) { s.publicationSources = r }
}
func (s *Service) ReadPublication(ctx context.Context, actor, id string) (domain.Publication, error) {
	var p domain.Publication
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		p, err = tx.ReadPublication(ctx, id)
		if err != nil {
			return err
		}
		if p.Actor != actor {
			return domain.ErrUnauthorized
		}
		return nil
	})
	return p, err
}

type publicationBasis struct {
	run     domain.Run
	project domain.Project
	plan    domain.ReplayPlan
	result  domain.ReplayResult
	prior   *domain.Publication
}

func publicationState(ctx context.Context, tx ports.StateTx, actor string, c domain.PublicationCommand) (publicationBasis, error) {
	var b publicationBasis
	r, err := tx.ReadRun(ctx, c.ImprovementRunID)
	if err != nil {
		return b, err
	}
	if r.Request.Actor != actor {
		return b, domain.ErrUnauthorized
	}
	b.run = r
	prior, err := tx.FindPublication(ctx, r.ID, c.CommandID)
	if err == nil {
		if prior.Actor != actor || !reflect.DeepEqual(prior.Command, c) {
			return b, domain.ErrConflict
		}
		b.prior = &prior
		return b, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return b, err
	}
	if r.Improvement == nil {
		return b, domain.ErrConflict
	}
	for _, v := range r.Improvement.Proposal.Command.Findings {
		f, err := tx.ReadEvolutionFinding(ctx, v.ID)
		if err != nil {
			return b, err
		}
		if f.Version != v.Version || f.Owner != actor {
			return b, domain.ErrConflict
		}
	}
	b.project, err = tx.ReadProject(ctx, r.Request.ProjectID)
	if err != nil {
		return b, err
	}
	if b.project.Owner != actor {
		return b, domain.ErrUnauthorized
	}
	e, err := tx.ReadReplayExecution(ctx, c.ReplayExecutionID)
	if err != nil {
		return b, err
	}
	if e.Actor != actor {
		return b, domain.ErrUnauthorized
	}
	b.plan, err = tx.ReadReplayPlan(ctx, e.Command.PlanID)
	if err != nil {
		return b, err
	}
	b.result, err = tx.ReadReplayResult(ctx, e.ID)
	return b, err
}

// PublishImprovement records a human-reviewed adoption. It does not merge a PR,
// change an active source, resolve a Finding or deploy a control binary.
func (s *Service) PublishImprovement(ctx context.Context, actor string, c domain.PublicationCommand) (domain.Publication, error) {
	if err := s.AuthorizeOperator(actor); err != nil {
		return domain.Publication{}, err
	}
	if !c.Valid() {
		return domain.Publication{}, domain.ErrInvalidRequest
	}
	var basis publicationBasis
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		basis, err = publicationState(ctx, tx, actor, c)
		return err
	})
	if err != nil {
		return domain.Publication{}, err
	}
	if basis.prior != nil {
		return *basis.prior, nil
	}
	validated, err := s.ReadValidatedResult(ctx, c.ImprovementRunID, actor)
	if err != nil {
		return domain.Publication{}, fmt.Errorf("validated candidate: %w", err)
	}
	if err := domain.ValidatePublicationBasis(c, basis.run, basis.plan, basis.result, validated.Candidate); err != nil {
		return domain.Publication{}, fmt.Errorf("publication basis: %w", err)
	}
	if err := s.verifyPublicationReplay(ctx, basis); err != nil {
		return domain.Publication{}, fmt.Errorf("replay evidence: %w", err)
	}
	if err := s.verifyPublicationSource(ctx, basis.project, c); err != nil {
		return domain.Publication{}, fmt.Errorf("committed source: %w", err)
	}
	p := domain.Publication{ID: rand.Text(), Actor: actor, Command: c, ProposalID: basis.run.Improvement.Proposal.ID, CreatedAt: s.now().UnixMilli()}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := publicationState(ctx, tx, actor, c)
		if err != nil {
			return err
		}
		if current.prior != nil {
			p = *current.prior
			return nil
		}
		if !reflect.DeepEqual(current, basis) {
			return domain.ErrConflict
		}
		prior, err := tx.ReadActivation(ctx, c.Kind, c.Scope)
		if err == nil {
			p.Rollback = &prior
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err := tx.PutArtifact(ctx, c.Snapshot); err != nil {
			return err
		}
		return tx.InsertPublication(ctx, p)
	})
	return p, err
}
func (s *Service) verifyPublicationReplay(ctx context.Context, b publicationBasis) error {
	verified := map[domain.ArtifactRef]bool{}
	for _, o := range b.result.Observations {
		for _, ref := range o.Evidence {
			if err := s.verifyEvidence(ctx, ref); err != nil {
				return err
			}
			verified[ref] = true
		}
	}
	comparison := domain.CompareReplay(b.plan.Spec, b.result.Observations, verified)
	if comparison.Quality != domain.Pass || comparison.BudgetStatus != "within" {
		return domain.ErrEvidenceUnavailable
	}
	for _, v := range b.run.Improvement.Proposal.Command.Findings {
		var review domain.FindingReview
		err := s.store.Transact(ctx, func(tx ports.StateTx) error {
			var err error
			f, err := tx.ReadEvolutionFinding(ctx, v.ID)
			if err != nil {
				return err
			}
			review, err = tx.ReadFindingReview(ctx, v.ID, f.LastReviewID)
			return err
		})
		if err != nil {
			return err
		}
		for _, ref := range review.Command.Evidence {
			if err := s.verifyEvidence(ctx, ref); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Service) verifyPublicationSource(ctx context.Context, p domain.Project, c domain.PublicationCommand) error {
	if s.publicationSources == nil || s.trustValidator == nil || s.evidence == nil {
		return domain.ErrUnsupported
	}
	if err := s.trustValidator.Validate(ctx, c.Kind, c.Scope, c.Snapshot); err != nil {
		return err
	}
	data, err := s.evidence.Read(ctx, c.Snapshot)
	if err != nil {
		return err
	}
	files, err := s.publicationSources.ReadPublicationFiles(ctx, p, c.CommitOID, c.SourcePath)
	if err != nil {
		return err
	}
	if c.Kind == "settings" {
		if len(files) != 1 || files[0].Path != c.SourcePath {
			return domain.ErrConflict
		}
		var a, b domain.SettingsSnapshot
		if err := domain.DecodeStrict(data, &a); err != nil {
			return err
		}
		if err := domain.DecodeStrict(files[0].Data, &b); err != nil {
			return err
		}
		if !reflect.DeepEqual(a, b) {
			return domain.ErrConflict
		}
		return nil
	}
	var snapshot domain.SkillSnapshot
	if err := domain.DecodeStrict(data, &snapshot); err != nil {
		return err
	}
	if len(files) != len(snapshot.Files) {
		return domain.ErrConflict
	}
	expected := map[string]domain.ArtifactRef{}
	for _, f := range snapshot.Files {
		key := path.Join(c.SourcePath, f.Skill, f.Path)
		if _, exists := expected[key]; exists {
			return domain.ErrConflict
		}
		expected[key] = f.Content
	}
	for _, f := range files {
		ref, ok := expected[f.Path]
		if !ok {
			return domain.ErrConflict
		}
		raw, err := s.evidence.Read(ctx, ref)
		if err != nil {
			return err
		}
		if !bytes.Equal(raw, f.Data) {
			return domain.ErrConflict
		}
		delete(expected, f.Path)
	}
	if len(expected) != 0 {
		return domain.ErrConflict
	}
	return nil
}
