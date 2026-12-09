package planning

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"slices"
)

func replaySettings(run domain.Run, w domain.WorkflowSettings) (domain.WorkflowSettings, error) {
	b := run.Request.Replay
	if b == nil {
		return w, nil
	}
	if !b.Valid() || run.Request.Routing == nil || w.Name != "inquiry" || w.Version != b.Conditions.WorkflowVersion || len(w.Steps) != 1 || w.Steps[0].Mutable || len(w.Steps[0].RequiredRoles) != 0 || len(w.Steps[0].Checks) != 0 {
		return w, domain.ErrUnsupported
	}
	w.Roles = slices.Clone(w.Roles)
	for i, role := range w.Roles {
		if role.Role != w.Steps[0].Role {
			continue
		}
		if role.Mode != "inquiry" || role.Adapter != b.Conditions.Adapter || role.Model != b.Conditions.Model || role.Effort != b.Conditions.Effort || role.SessionPolicy != b.Conditions.SessionPolicy {
			return w, domain.ErrConflict
		}
		w.Roles[i].TimeoutMillis = min(role.TimeoutMillis, b.ElapsedMillis/b.Calls)
	}
	w.BudgetCalls = min(w.BudgetCalls, b.Calls)
	w.GateReserve = 0
	w.ModelTimeBudgetMillis = b.ElapsedMillis
	return w, workflow.ValidateSettings(w)
}
