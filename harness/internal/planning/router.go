package planning

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"slices"
)

// Router selects registered workflows; it never allocates execution or reduces
// an unsupported completion goal to an answer. Ambiguous mutation planning is a
// separate capability, not a hidden call to an unbudgeted classifier model.
type Router struct {
	compiler *Compiler
	grade    string
}

func NewRouter(compiler *Compiler, grade string) (*Router, error) {
	if compiler == nil || !slices.Contains([]string{"lean", "standard", "deep"}, grade) {
		return nil, domain.ErrInvalidRequest
	}
	return &Router{compiler, grade}, nil
}
func (r *Router) Supports(run domain.Run) bool { return run.Request.Goal == domain.GoalAnswer }
func (r *Router) ProposePlan(ctx context.Context, run domain.Run, workspace domain.WorkspaceID, source domain.SourceBinding) (domain.Plan, error) {
	if !r.Supports(run) {
		return domain.Plan{}, domain.ErrUnsupported
	}
	return r.compiler.CompileFromSource(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, r.grade, workspace, source)
}
