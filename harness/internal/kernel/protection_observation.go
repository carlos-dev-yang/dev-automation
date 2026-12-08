package kernel

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithProtectionReader(reader ports.ProtectionReader) Option {
	return func(s *Service) { s.protectionReader = reader }
}
func (s *Service) ReadIntegrationProtection(ctx context.Context, actor string, q domain.ProtectionObservationQuery) (domain.ProtectionObservation, error) {
	var r domain.ProtectionObservation
	if !q.Valid() {
		return r, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		project, err := tx.ReadProject(ctx, q.ProjectID)
		if err != nil {
			return err
		}
		if actor == "" || project.Owner != actor {
			return domain.ErrUnauthorized
		}
		r, err = tx.ReadProtectionObservation(ctx, q)
		return err
	})
	return r, err
}

// ObserveIntegrationProtection records server facts against a fixed declaration.
// It neither starts a Run nor grants execution, publication or merge authority.
func (s *Service) ObserveIntegrationProtection(ctx context.Context, actor string, c domain.ProtectionObserveCommand) (domain.ProtectionObservation, error) {
	var r domain.ProtectionObservation
	if !s.operators[actor] {
		return r, domain.ErrUnauthorized
	}
	if err := c.Validate(); err != nil {
		return r, err
	}
	q := domain.ProtectionObservationQuery{ProjectID: c.ProjectID, RemoteID: c.RemoteID, CommandID: c.CommandID}
	prior, err := s.ReadIntegrationProtection(ctx, actor, q)
	if err == nil {
		if prior.Command != c {
			return r, domain.ErrConflict
		}
		return prior, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return r, err
	}
	if s.protectionReader == nil {
		return r, domain.ErrUnsupported
	}
	r = domain.ProtectionObservation{Scope: "server_protection_facts", Owner: actor, Command: c, Rulesets: []domain.RulesetObservation{}, Failures: []domain.ProtectionReadFailure{}, StartedAt: s.now().UnixMilli()}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		r.Policy, err = tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: c.ProjectID, RemoteID: c.RemoteID})
		if err != nil {
			return err
		}
		if !r.Policy.Valid() || r.Policy.Owner != actor || r.Policy.Revision != c.PolicyRevision || r.Policy.Hash != c.PolicyHash {
			return domain.ErrConflict
		}
		current, err := protectionBasisCurrent(ctx, tx, r)
		if err != nil {
			return err
		}
		if !current {
			return domain.ErrConflict
		}
		return nil
	})
	if err != nil {
		return domain.ProtectionObservation{}, err
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	s.collectProtection(bounded, &r)
	cancel()
	r.CompletedAt = s.now().UnixMilli()
	save, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer done()
	err = s.store.Transact(save, func(tx ports.StateTx) error {
		prior, err := tx.ReadProtectionObservation(save, q)
		if err == nil {
			if prior.Owner != actor || prior.Command != c {
				return domain.ErrConflict
			}
			r = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		r.BasisCurrent, err = protectionBasisCurrent(save, tx, r)
		if err != nil {
			return err
		}
		assessment := domain.AssessProtectionBaseline(r)
		r.BaselineAssessment = &assessment
		required := domain.CollectRequiredChecks(r)
		r.RequiredChecks = &required
		r.Sequence, err = tx.InsertProtectionObservation(save, r)
		return err
	})
	if err != nil {
		return domain.ProtectionObservation{}, err
	}
	return r, nil
}
func protectionBasisCurrent(ctx context.Context, tx ports.StateTx, r domain.ProtectionObservation) (bool, error) {
	project, err := tx.ReadProject(ctx, r.Command.ProjectID)
	if err != nil {
		return false, err
	}
	policy, err := tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: r.Command.ProjectID, RemoteID: r.Command.RemoteID})
	if err != nil {
		return false, err
	}
	repository, err := tx.ReadPRRepository(ctx, r.Command.ProjectID, r.Command.RemoteID)
	if err != nil {
		return false, err
	}
	return project == r.Policy.Project && project.Owner == r.Owner && repository == r.Policy.Repository && reflect.DeepEqual(policy, r.Policy), nil
}
func protectionFailure(r *domain.ProtectionObservation, component string, id int64, code string) {
	r.Failures = append(r.Failures, domain.ProtectionReadFailure{Component: component, RulesetID: id, Code: code})
}
func (s *Service) collectProtection(ctx context.Context, r *domain.ProtectionObservation) {
	request := domain.BranchProtectionRequest{Repository: r.Policy.Repository.Registration.Repository, Branch: strings.TrimPrefix(r.Policy.Repository.Remote.Registration.StableRef, "refs/heads/")}
	before, err := s.protectionReader.ReadBranchRules(ctx, request)
	if before.Valid() {
		r.ActiveBefore = &before
	}
	if err != nil || !before.Valid() {
		protectionFailure(r, "active_before", 0, "rules_unavailable")
	}
	classic, readErr := s.protectionReader.ReadBranchProtection(ctx, request)
	if classic.Valid() {
		r.Classic = &classic
	}
	if readErr != nil || !classic.Valid() {
		protectionFailure(r, "classic", 0, "classic_unavailable")
	}
	if err == nil && before.Valid() {
		s.collectRulesetDetails(ctx, r, before)
	}
	after, err := s.protectionReader.ReadBranchRules(ctx, request)
	if after.Valid() {
		r.ActiveAfter = &after
	}
	if err != nil || !after.Valid() {
		protectionFailure(r, "active_after", 0, "rules_unavailable")
	}
	r.SourcesConsistent = r.MatchingSources()
	if !r.SourcesConsistent && len(r.Failures) == 0 {
		protectionFailure(r, "sources", 0, "source_mismatch")
	}
}
func (s *Service) collectRulesetDetails(ctx context.Context, r *domain.ProtectionObservation, before domain.BranchRulesObservation) {
	ids := []int64{}
	seen := map[int64]bool{}
	for _, rule := range before.Rules {
		if !seen[rule.RulesetID] {
			ids = append(ids, rule.RulesetID)
			seen[rule.RulesetID] = true
		}
	}
	if len(ids) > 16 {
		protectionFailure(r, "rulesets", 0, "ruleset_limit")
		return
	}
	slices.Sort(ids)
	for _, id := range ids {
		if ctx.Err() != nil {
			protectionFailure(r, "rulesets", id, "observation_interrupted")
			return
		}
		detail, err := s.protectionReader.ReadRuleset(ctx, domain.RulesetRequest{Repository: r.Policy.Repository.Registration.Repository, ID: id})
		if detail.Valid() {
			r.Rulesets = append(r.Rulesets, detail)
		}
		if err != nil || !detail.Valid() || detail.ID != id {
			protectionFailure(r, "rulesets", id, "ruleset_unavailable")
		}
	}
}
