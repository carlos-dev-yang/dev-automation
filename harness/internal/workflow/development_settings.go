package workflow

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"reflect"
	"slices"
)

// Settings contain fixed phase templates. Slice/checkpoint expansion follows
// an accepted Blueprint; these templates are not six ready execution Steps.
func validateDevelopmentSettings(w domain.WorkflowSettings) error {
	d := w.Development
	if w.Version != "v2.4" || len(w.Steps) != 6 || d == nil || !slices.Contains([]string{"within_scope", "owner"}, d.BlueprintApprovalMode) || d.MaxRecoveryAttempts < 0 || int64(d.MaxRecoveryAttempts) > w.BudgetCalls || w.GateReserve < 2 {
		return domain.ErrInvalidRequest
	}
	checks, err := blueprintChecks(d.Checks)
	if err != nil {
		return err
	}
	for _, check := range d.Checks {
		if check.Command == domain.FrameCheckSpec().Command || check.Command == domain.BlueprintCheckSpec().Command {
			return domain.ErrInvalidRequest
		}
	}
	if err := developmentTemplates(w); err != nil {
		return err
	}
	if !reflect.DeepEqual(w.Steps[0].Checks, []domain.CheckSpec{domain.FrameCheckSpec()}) || !reflect.DeepEqual(w.Steps[1].Checks, []domain.CheckSpec{domain.BlueprintCheckSpec()}) || !validDevelopmentGate0(w) || len(w.Steps[3].Checks) != 0 || len(w.Steps[4].Checks) != 0 {
		return domain.ErrInvalidRequest
	}
	if (d.BlueprintApprovalMode == "within_scope" && len(w.Steps[2].RequiredRoles) == 0) || len(w.Steps[5].RequiredRoles) != 2 || w.BudgetCalls < int64(5+len(w.Steps[2].RequiredRoles)) {
		return domain.ErrInvalidRequest
	}
	seenChecks := map[string]bool{}
	required := false
	for _, check := range w.Steps[5].Checks {
		if seenChecks[check.ID] || !reflect.DeepEqual(check, checks[check.ID]) {
			return domain.ErrInvalidRequest
		}
		seenChecks[check.ID] = true
		required = required || check.Required
	}
	if !required {
		return domain.ErrInvalidRequest
	}
	return nil
}
func developmentEvaluators(step domain.WorkflowStep, roles map[string]domain.RolePolicy) error {
	seen := map[string]bool{}
	for _, name := range step.RequiredRoles {
		if seen[name] || name == step.Role || roles[name].Mode != "evaluate" {
			return domain.ErrInvalidRequest
		}
		seen[name] = true
	}
	return nil
}

func developmentTemplates(w domain.WorkflowSettings) error {
	names := []string{"frame", "blueprint", "gate0", "slice", "checkpoint", "final"}
	kinds := []domain.StepKind{domain.StepPlan, domain.StepPlan, domain.StepGate, domain.StepWork, domain.StepGate, domain.StepGate}
	roles := map[string]domain.RolePolicy{}
	for _, role := range w.Roles {
		roles[role.Role] = role
	}
	for i, step := range w.Steps {
		if step.Name != names[i] || step.Kind != kinds[i] || step.Mutable != (i == 3) {
			return domain.ErrInvalidRequest
		}
		expectedMode := "work"
		if i < 3 {
			expectedMode = "plan"
		}
		if roles[step.Role].Mode != expectedMode {
			return domain.ErrInvalidRequest
		}
		if i == 2 || i == 5 {
			if err := developmentEvaluators(step, roles); err != nil {
				return err
			}
		} else if len(step.RequiredRoles) != 0 {
			return domain.ErrInvalidRequest
		}
	}
	return nil
}

func validDevelopmentGate0(w domain.WorkflowSettings) bool {
	if len(w.Steps[2].RequiredRoles) > 0 {
		return len(w.Steps[2].Checks) == 0
	}
	return w.Development.BlueprintApprovalMode == "owner" && reflect.DeepEqual(w.Steps[2].Checks, []domain.CheckSpec{domain.BlueprintCheckSpec()})
}
