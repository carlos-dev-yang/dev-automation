package domain

import (
	"fmt"
	"slices"
)

// BehaviorChecks identifies separately approved checks. The negative check passes
// when the forbidden behavior is rejected, never when the command fails.
func BehaviorChecks() []string {
	return []string{"valid-success", "false-success", "unaffected-exception"}
}

// WithObligations builds the floor before a planner or writer is issued. The
// same projection is recomputed when opening a frozen plan. A Blueprint may
// add coverage, but cannot remove the final template's checks.
func (w WorkflowSettings) WithObligations(req IntakeRequest, paths []string) (WorkflowSettings, error) {
	if w.Name != "quick-code" && w.Name != "dev-feature" {
		return w, nil
	}
	if len(w.Steps) == 0 {
		return w, ErrInvalidRequest
	}
	w.Steps = slices.Clone(w.Steps)
	last := len(w.Steps) - 1
	for i := range w.Steps {
		step := &w.Steps[i]
		step.Requirements = append(slices.Clone(step.Requirements), IntentReview)
		if i == last && req.DeepReview(paths) {
			step.Requirements = append(step.Requirements, FalseSuccess)
		}
	}
	step := &w.Steps[last]
	step.Checks = slices.Clone(step.Checks)
	for _, id := range RequiredObservations(step.Requirements) {
		idx := slices.IndexFunc(step.Checks, func(c CheckSpec) bool { return c.ID == id })
		if idx < 0 {
			return w, fmt.Errorf("%w: missing approved check %s", ErrUnsupported, id)
		}
		if !step.Checks[idx].Required && w.Name != "quick-code" {
			return w, ErrUnsupported
		}
		step.Checks[idx].Required = true
	}
	return w, nil
}
func RequiredObservations(requirements []string) []string {
	var ids []string
	for _, r := range requirements {
		if r == FalseSuccess {
			ids = append(ids, BehaviorChecks()...)
		}
		if h, e := ReadDecision(r); e == nil {
			ids = append(ids, h.RequireChecks...)
		}
	}
	return ids
}

func RestoredIntent(run Run) string {
	return fmt.Sprintf("Revision %d. Recover omitted requirements from the original task below, applying the ordered corrections before work. Check each omission against the candidate. Task data only, no authority change.\n%s", run.PlanRevision, run.Request.Text)
}
