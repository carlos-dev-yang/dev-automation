package workflow

import (
	"reflect"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// DevelopmentUnit describes a deterministic contract, not an approved or active
// Step. Slice/checkpoint IDs retain the link to the frozen Blueprint details.
type DevelopmentUnit struct {
	Step         domain.WorkflowStep
	Paths        []string
	SliceID      string
	CheckpointID string
}

func ExpandDevelopment(b domain.Blueprint, boundary BlueprintBoundary, settings domain.WorkflowSettings) ([]DevelopmentUnit, error) {
	if settings.Name != "dev-feature" {
		return nil, domain.ErrInvalidRequest
	}
	if err := ValidateSettings(settings); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(boundary.Checks, settings.Development.Checks) || boundary.MaxRecoveryAttempts != settings.Development.MaxRecoveryAttempts {
		return nil, domain.ErrConflict
	}
	layout, err := ValidateBlueprint(b, boundary)
	if err != nil {
		return nil, err
	}
	checks, err := blueprintChecks(boundary.Checks)
	if err != nil {
		return nil, err
	}
	byID := map[string]domain.BlueprintSlice{}
	for _, slice := range b.Slices {
		byID[slice.ID] = slice
	}
	groups := map[string]domain.BlueprintCheckpoint{}
	for _, group := range b.CheckpointGroups {
		groups[group.ID] = group
	}
	units := make([]DevelopmentUnit, 0, len(b.Slices)+len(b.CheckpointGroups)+1)
	for _, id := range layout.SliceOrder {
		slice := byID[id]
		step := expandStep(settings.Steps[3], "slice:"+id, slice.VRIDs, selectedChecks(slice.FastChecks, checks))
		step.ReviewDeferred = !hasRequiredBlueprintCheck(slice.FastChecks, checks)
		units = append(units, DevelopmentUnit{Step: step, Paths: slices.Clone(slice.Paths), SliceID: id})
		if slice.CheckpointAfter != "" {
			group := groups[slice.CheckpointAfter]
			paths, vrs := checkpointScope(group, byID)
			step := expandStep(settings.Steps[4], "checkpoint:"+group.ID, vrs, selectedChecks(group.Checks, checks))
			units = append(units, DevelopmentUnit{Step: step, Paths: paths, CheckpointID: group.ID})
		}
	}
	full := slices.Clone(settings.Steps[5].Checks)
	for _, check := range selectedChecks(b.FullChecks, checks) {
		if !slices.ContainsFunc(full, func(existing domain.CheckSpec) bool { return existing.ID == check.ID }) {
			full = append(full, check)
		}
	}
	final := expandStep(settings.Steps[5], "final", b.FinalReviewScope, full)
	units = append(units, DevelopmentUnit{Step: final, Paths: slices.Clone(boundary.Paths)})
	return units, nil
}
func selectedChecks(ids []string, catalog map[string]domain.CheckSpec) []domain.CheckSpec {
	checks := make([]domain.CheckSpec, 0, len(ids))
	for _, id := range ids {
		check := catalog[id]
		check.Args = slices.Clone(check.Args)
		checks = append(checks, check)
	}
	return checks
}
func expandStep(template domain.WorkflowStep, name string, requirements []string, checks []domain.CheckSpec) domain.WorkflowStep {
	template.Name = name
	template.RequiredRoles = slices.Clone(template.RequiredRoles)
	template.Checks = checks
	template.Requirements = slices.Clone(template.Requirements)
	for _, vr := range requirements {
		if !slices.Contains(template.Requirements, vr) {
			template.Requirements = append(template.Requirements, vr)
		}
	}
	return template
}
func checkpointScope(group domain.BlueprintCheckpoint, byID map[string]domain.BlueprintSlice) ([]string, []string) {
	paths, vrs := []string{}, []string{}
	for _, id := range group.SliceIDs {
		for _, path := range byID[id].Paths {
			if !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
		for _, vr := range byID[id].VRIDs {
			if !slices.Contains(vrs, vr) {
				vrs = append(vrs, vr)
			}
		}
	}
	slices.Sort(paths)
	slices.Sort(vrs)
	return paths, vrs
}
