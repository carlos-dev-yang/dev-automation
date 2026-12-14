package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"slices"
)

// Check the effective pair after the tentative write, under the same rollback boundary.
func (s *Service) saveCompatible(ctx context.Context, tx ports.StateTx, a domain.Activation, expected int64) error {
	if err := tx.SaveActivation(ctx, a, expected); err != nil {
		return err
	}
	scopes := []string{a.Scope}
	if a.Scope == "global" {
		var err error
		scopes, err = tx.ActivationScopes(ctx)
		if err != nil {
			return err
		}
	}
	for _, project := range scopes {
		refs, err := tx.ActiveSources(ctx, project)
		if err != nil {
			return err
		}
		if len(refs) != 2 || !slices.ContainsFunc(refs, func(r domain.TrustSourceRef) bool { return r.Kind == a.Kind && r.Scope == a.Scope }) {
			continue
		}
		if err := s.checkBindings(ctx, project, refs); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) checkBindings(ctx context.Context, project string, refs []domain.TrustSourceRef) error {
	sources := map[string]domain.ArtifactRef{}
	for _, ref := range refs {
		sources[ref.Kind] = ref.Snapshot
	}
	raw, err := s.evidence.Read(ctx, sources["settings"])
	if err != nil {
		return err
	}
	var settings domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &settings); err != nil {
		return err
	}
	if err := settings.Validate(); err != nil {
		return err
	}
	catalog, err := skillset.LoadSnapshot(ctx, s.evidence, sources["skills"])
	if err != nil {
		return err
	}
	for _, w := range settings.Workflows {
		for _, step := range w.Steps {
			for _, role := range w.Roles {
				if step.Role != role.Role && !slices.Contains(step.RequiredRoles, role.Role) {
					continue
				}
				bundle, err := catalog.Select(skillset.WorkflowQuery(project, step, role))
				if err != nil {
					return err
				}
				schema, err := domain.ReportSchema(role.ReportSchema)
				if err != nil {
					return err
				}
				if len(schema)+len(bundle.Must) > role.ContextBudgetBytes {
					return domain.ErrInputBudget
				}
			}
		}
	}
	return nil
}
