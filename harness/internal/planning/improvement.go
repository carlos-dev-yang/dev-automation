package planning

import (
	"reflect"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func improvementAssessment(run domain.Run, a workflow.Assessment) error {
	if !run.ValidImprovement() {
		return domain.ErrConflict
	}
	if run.Improvement != nil && !reflect.DeepEqual(a, run.Request.Routing.Assessment) {
		return domain.ErrConflict
	}
	return nil
}

func validateImprovementSnapshot(run domain.Run, p planSnapshot) error {
	if err := improvementAssessment(run, p.Assessment); err != nil {
		return err
	}
	if !reflect.DeepEqual(p.Improvement, run.Improvement) {
		return domain.ErrConflict
	}
	return nil
}

func improvementSettings(run domain.Run, w domain.WorkflowSettings) (domain.WorkflowSettings, error) {
	if run.Improvement == nil {
		return w, nil
	}
	if !run.ValidImprovement() {
		return w, domain.ErrConflict
	}
	kind := run.Improvement.Proposal.Command.Kind
	if (kind == "control" && w.Name != "dev-feature") || (kind == "skill" && w.Name != "quick-code" && w.Name != "dev-feature") {
		return w, domain.ErrUnsupported
	}
	w.BudgetCalls = min(w.BudgetCalls, run.Improvement.Proposal.Command.MaxCalls)
	if w.BudgetCalls <= w.GateReserve {
		return w, domain.ErrInvalidRequest
	}
	if kind == "skill" {
		final := w.Steps[len(w.Steps)-1]
		if !slices.ContainsFunc(final.Checks, skillValidation) {
			return w, domain.ErrUnsupported
		}
		for _, step := range w.Steps {
			if !step.Mutable {
				continue
			}
			role := slices.IndexFunc(w.Roles, func(r domain.RolePolicy) bool { return r.Role == step.Role })
			if role < 0 || !slices.Contains(w.Roles[role].RequiredSkills, "ops-skill-evolution") {
				return w, domain.ErrUnsupported
			}
		}
	}
	return w, workflow.ValidateSettings(w)
}

// skills.validate resolves to a host-approved rd-harness binary. The settings
// snapshot pins the non-mutating command and candidate-local skills directory;
// the skills-only candidate cannot replace the registered executable.
func skillValidation(c domain.CheckSpec) bool {
	return c.Valid() && c.Required && c.ID == "skill-validation" && c.Command == "skills.validate" && slices.Equal(c.Args, []string{"validate-skills", "--skills-root", "skills"})
}
