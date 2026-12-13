package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
)

// PinDecisions builds the exact snapshot being submitted for operator approval.
func (s *Service) PinDecisions(ctx context.Context, cfg *domain.SettingsSnapshot) error {
	if len(cfg.DecisionPins) == 0 && len(cfg.DecisionMarkdown) == 0 {
		return nil
	}
	if len(cfg.DecisionPins) == 0 || s.publicationSources == nil {
		return domain.ErrInvalidRequest
	}
	seen := map[string]bool{}
	var sections []string
	for i := range cfg.DecisionPins {
		p := &cfg.DecisionPins[i]
		if seen[p.ID] || cfg.Scope != "global" && cfg.Scope != p.Project {
			return domain.ErrConflict
		}
		seen[p.ID] = true
		if err := s.verifyProposalLink(ctx, *p); err != nil {
			return err
		}
		project, err := s.store.ReadProject(ctx, p.Project)
		if err != nil {
			return err
		}
		files, err := s.publicationSources.ReadPublicationFiles(ctx, project, p.OID, p.Path)
		if err != nil {
			return err
		}
		if len(files) != 1 || files[0].Path != p.Path {
			return domain.ErrConflict
		}
		section, err := p.Extract(files[0].Data)
		if err != nil {
			return err
		}
		sections = append(sections, section)
	}
	if len(cfg.DecisionMarkdown) > 0 && !slices.Equal(cfg.DecisionMarkdown, sections) {
		return domain.ErrConflict
	}
	cfg.DecisionMarkdown = sections
	return nil
}
func (s *Service) verifyDecisionOrigin(ctx context.Context, kind string, ref domain.ArtifactRef) error {
	if kind != "settings" {
		return nil
	}
	raw, err := s.evidence.Read(ctx, ref)
	if err != nil {
		return err
	}
	var cfg domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &cfg); err != nil {
		return err
	}
	if cfg.Chat != nil {
		if err := cfg.Chat.Supported(s.chatCapability); err != nil {
			return err
		}
	}
	if len(cfg.DecisionMarkdown) != len(cfg.DecisionPins) {
		return domain.ErrConflict
	}
	for _, p := range cfg.DecisionPins {
		if p.FileHash == "" || p.SectionHash == "" {
			return domain.ErrConflict
		}
	}
	return s.PinDecisions(ctx, &cfg)
}
func corrections(ctx context.Context, tx ports.StateTx, id domain.RunID) ([]domain.Correction, error) {
	confirmed := map[string]bool{}
	var history []domain.Correction
	var cursor int64
	for {
		page, err := tx.RunEventPage(ctx, id, cursor)
		if err != nil {
			return nil, err
		}
		for _, event := range page.Events {
			if event.Kind == "decision.scope_confirmed" {
				confirmed[event.EntityID] = true
			}
			if event.Kind != "decision.answered" {
				continue
			}
			d, err := tx.ReadDecision(ctx, event.EntityID)
			if err != nil {
				return nil, err
			}
			if d.RunID != id || d.Status != "answered" || d.Answer == "" {
				return nil, domain.ErrConflict
			}
			history = append(history, domain.Correction{ScopeConfirmed: confirmed[d.ID], Sequence: event.Sequence, Revision: d.PlanRevision, Step: d.StepID, ID: d.ID, Details: d.Details, Answer: d.Answer})
		}
		if !page.HasMore {
			return history, nil
		}
		cursor = page.NextSequence
	}
}
