package workflow

import (
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// DevelopmentRecovery is a proposed revision layout, not execution authority.
// Historical candidates stay in their original revisions. The kernel must bind
// their provenance, the failed baseline and the cumulative recovery budget.
type DevelopmentRecovery struct {
	FailedStep      string
	ExecutedThrough string
	Roots           []string
	AffectedSlices  []string
	RepairSlices    []string
	PreservedSlices []string
	MaxAttempts     int
	Units           []DevelopmentUnit
}

func ExpandDevelopmentRecovery(b domain.Blueprint, boundary BlueprintBoundary, settings domain.WorkflowSettings, failedStep string) (DevelopmentRecovery, error) {
	return ExpandDevelopmentRecoveryThrough(b, boundary, settings, failedStep, failedStep)
}

// ExpandDevelopmentRecoveryThrough carries the greatest original execution
// boundary reached by any parent revision. Rechecked gates cannot move it back.
func ExpandDevelopmentRecoveryThrough(b domain.Blueprint, boundary BlueprintBoundary, settings domain.WorkflowSettings, failedStep, executedThrough string) (DevelopmentRecovery, error) {
	var result DevelopmentRecovery
	units, err := ExpandDevelopment(b, boundary, settings)
	if err != nil {
		return result, err
	}
	index := slices.IndexFunc(units, func(u DevelopmentUnit) bool { return u.Step.Name == failedStep })
	if index < 0 {
		return result, domain.ErrInvalidRequest
	}
	frontier := slices.IndexFunc(units, func(u DevelopmentUnit) bool { return u.Step.Name == executedThrough })
	if frontier < index {
		return result, domain.ErrInvalidRequest
	}
	if b.RecoveryAttempts == 0 {
		return result, domain.ErrUnsupported
	}
	roots := recoveryRoots(b, units[index])
	affected, err := AffectedSlices(b, roots)
	if err != nil {
		return result, err
	}
	result = DevelopmentRecovery{FailedStep: failedStep, ExecutedThrough: executedThrough, Roots: roots, AffectedSlices: affected, MaxAttempts: b.RecoveryAttempts, RepairSlices: []string{}, PreservedSlices: []string{}}
	paths, vrs := []string{}, []string{}
	checks := []domain.CheckSpec{}
	for _, unit := range units[:frontier+1] {
		if unit.SliceID == "" {
			continue
		}
		if !slices.Contains(affected, unit.SliceID) {
			result.PreservedSlices = append(result.PreservedSlices, unit.SliceID)
			continue
		}
		result.RepairSlices = append(result.RepairSlices, unit.SliceID)
		paths = appendUnique(paths, unit.Paths...)
		vrs = appendUnique(vrs, unit.Step.Requirements...)
		for _, check := range unit.Step.Checks {
			if !slices.ContainsFunc(checks, func(existing domain.CheckSpec) bool { return existing.ID == check.ID }) {
				checks = append(checks, check)
			}
		}
	}
	if len(result.RepairSlices) == 0 {
		return DevelopmentRecovery{}, domain.ErrConflict
	}
	slices.Sort(paths)
	repair := expandStep(settings.Steps[3], "recovery:"+failedStep, vrs, checks)
	repair.ReviewDeferred = !slices.ContainsFunc(checks, func(c domain.CheckSpec) bool { return c.Required })
	result.Units = []DevelopmentUnit{{Step: repair, Paths: paths}}
	// Recheck completed checkpoints conservatively. This emits no replay workers
	// and makes no claim that declared dependencies capture every interaction.
	for i, unit := range units {
		if unit.SliceID != "" && i <= frontier {
			continue
		} // Repair/preserve, never fresh work.
		result.Units = append(result.Units, unit)
	}
	return result, nil
}

func recoveryRoots(b domain.Blueprint, failed DevelopmentUnit) []string {
	if failed.SliceID != "" {
		return []string{failed.SliceID}
	}
	if failed.CheckpointID != "" {
		for _, group := range b.CheckpointGroups {
			if group.ID == failed.CheckpointID {
				roots := slices.Clone(group.RecoveryScope)
				slices.Sort(roots)
				return roots
			}
		}
		return nil
	}
	roots := make([]string, 0, len(b.Slices))
	for _, slice := range b.Slices {
		roots = append(roots, slice.ID)
	}
	slices.Sort(roots)
	return roots
}

func appendUnique(values []string, more ...string) []string {
	for _, value := range more {
		if !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	return values
}
