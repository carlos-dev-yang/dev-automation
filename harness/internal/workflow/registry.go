// Package workflow contains pure planning rules. It never allocates execution.
package workflow

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"

	"maps"
	"path"
	"slices"
	"strings"
)

// Assessment is an explicit planning decision, not permission to write paths.
// Unknown risk/requirements must be resolved before a quick workflow is selected.
// Observed output scope must also be checked; these declarations are not a sandbox.
type Assessment = domain.TaskAssessment

type Definition struct {
	ID, Version    string
	Mutable        bool
	Evaluators     int
	RequiredChecks bool
}

var definitions = map[string]Definition{
	"dev-feature":    {ID: "dev-feature", Version: "v2.4", Mutable: true, Evaluators: 2, RequiredChecks: true},
	"inquiry":        {ID: "inquiry", Version: "v2.4", Evaluators: 0},
	"quick-document": {ID: "quick-document", Version: "v2.4", Mutable: true, Evaluators: 1},
	"quick-code":     {ID: "quick-code", Version: "v2.4", Mutable: true, Evaluators: 2, RequiredChecks: true},
}

// RegisteredIDs lists definitions, independent of a project's active settings.
func RegisteredIDs() []string {
	return slices.Sorted(maps.Keys(definitions))
}

func Lookup(id string) (Definition, error) {
	d, ok := definitions[id]
	if !ok {
		return d, domain.ErrUnsupported
	}
	return d, nil
}
func Select(a Assessment) (string, error) {
	if !a.RequirementsClear || len(a.RiskFlags) > 0 {
		return "", domain.ErrUnsupported
	}
	if a.Intent == "inquiry" {
		return "inquiry", nil
	}
	if len(a.Paths) == 0 {
		return "", domain.ErrUnsupported
	}
	for _, p := range a.Paths {
		if !domain.ValidSourcePath(p) {
			return "", domain.ErrUnsupported
		}
	}
	if !a.SingleSlice {
		if a.Intent == "code" {
			return "dev-feature", nil
		}
		return "", domain.ErrUnsupported
	}
	switch a.Intent {
	case "document":
		if !a.NonNormativeConfirmed {
			return "", domain.ErrUnsupported
		}
		for _, p := range a.Paths {
			if !documentPath(p) {
				return "", domain.ErrUnsupported
			}
		}
		return "quick-document", nil
	case "code":
		return "quick-code", nil
	default:
		return "", domain.ErrUnsupported
	}
}

func documentPath(p string) bool {
	base := strings.ToLower(path.Base(p))
	lower := strings.ToLower(p)
	if base == "agents.md" || base == "skill.md" || strings.HasPrefix(lower, "skills/") || strings.HasPrefix(lower, ".github/") {
		return false
	}
	return slices.Contains([]string{".md", ".txt", ".rst"}, path.Ext(lower))
}
func ValidateSettings(w domain.WorkflowSettings) error {
	if slices.ContainsFunc(w.Steps, func(step domain.WorkflowStep) bool { return step.ReviewDeferred }) {
		return domain.ErrInvalidRequest
	}
	if err := (domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "global", Workflows: []domain.WorkflowSettings{w}}).Validate(); err != nil {
		return err
	}
	d, err := Lookup(w.Name)
	if err != nil {
		return err
	}
	if w.Name == "dev-feature" {
		return validateDevelopmentSettings(w)
	}
	if w.Development != nil {
		return domain.ErrInvalidRequest
	}
	// P2 supports one work Step. Planning/slices are separate registered definitions,
	// never arbitrary extra steps smuggled through a quick-workflow settings file.
	if w.Version != d.Version || len(w.Steps) != 1 {
		return domain.ErrUnsupported
	}
	step := w.Steps[0]
	if w.Name == "inquiry" && len(step.Checks) > 0 {
		return domain.ErrUnsupported
	}
	if step.Kind != domain.StepWork || step.Mutable != d.Mutable || len(step.RequiredRoles) != d.Evaluators {
		return domain.ErrInvalidRequest
	}
	if w.GateReserve < int64(d.Evaluators) || w.BudgetCalls < int64(1+d.Evaluators) {
		return domain.ErrInvalidRequest
	}
	roles := map[string]domain.RolePolicy{}
	for _, r := range w.Roles {
		roles[r.Role] = r
	}
	main := roles[step.Role]
	if (d.Mutable && main.Mode != "work") || (!d.Mutable && main.Mode != "inquiry") {
		return domain.ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, r := range step.RequiredRoles {
		if r == step.Role || seen[r] || roles[r].Mode != "evaluate" {
			return domain.ErrInvalidRequest
		}
		seen[r] = true
	}
	required := false
	for _, c := range step.Checks {
		required = required || c.Required
	}
	if d.RequiredChecks && !required {
		return domain.ErrInvalidRequest
	}
	return nil
}
