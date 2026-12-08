package planning

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"path"
	"slices"
	"strings"
)

// Router selects registered workflows; it never allocates execution or reduces
// an unsupported completion goal to an answer. Ambiguous mutation planning is a
// separate capability, not a hidden call to an unbudgeted classifier model.
type Router struct {
	compiler           *Compiler
	grade              string
	protected          map[string][]string
	quickChanges       bool
	developmentChanges bool
	syncedGoal         bool
	remoteGoals        bool
}

type RouterOption func(*Router) error

func NewRouter(compiler *Compiler, grade string, options ...RouterOption) (*Router, error) {
	if compiler == nil || !slices.Contains([]string{"lean", "standard", "deep"}, grade) {
		return nil, domain.ErrInvalidRequest
	}
	router := &Router{compiler: compiler, grade: grade, protected: map[string][]string{}}
	for _, option := range options {
		if err := option(router); err != nil {
			return nil, err
		}
	}
	return router, nil
}
func (r *Router) Supports(run domain.Run) bool { _, _, err := r.selection(run); return err == nil }
func (r *Router) ProposePlan(ctx context.Context, run domain.Run, workspace domain.WorkspaceID, source domain.SourceBinding) (domain.Plan, error) {
	assessment, grade, err := r.selection(run)
	if err != nil {
		return domain.Plan{}, err
	}
	if assessment.Intent == "inquiry" {
		return r.compiler.CompileFromSource(ctx, run, assessment, grade, workspace, source)
	}
	return r.compiler.Compile(ctx, run, assessment, grade, workspace)
}
func (r *Router) selection(run domain.Run) (workflow.Assessment, string, error) {
	a := workflow.Assessment{Intent: "inquiry", RequirementsClear: true}
	grade := r.grade
	if hint := run.Request.Routing; hint != nil {
		if !hint.Valid() {
			return a, grade, domain.ErrInvalidRequest
		}
		a = hint.Assessment
		if hint.Grade != "" {
			grade = hint.Grade
		}
	}
	if run.Request.Goal == domain.GoalAnswer {
		if a.Intent != "inquiry" {
			return a, grade, domain.ErrUnsupported
		}
	} else {
		hint := run.Request.Routing
		if (!r.quickChanges && !r.developmentChanges) || !r.supportsGoal(run.Request.Goal) || hint == nil || !hint.RiskReviewed || a.Intent == "inquiry" {
			return a, grade, domain.ErrUnsupported
		}
		for _, p := range a.Paths {
			if (governedPath(p) && run.Improvement == nil) || r.protectedPath(run.Request.ProjectID, p) {
				return a, grade, domain.ErrUnsupported
			}
		}
	}
	if err := improvementAssessment(run, a); err != nil {
		return a, grade, err
	}
	id, err := workflow.Select(a)
	if (id == "dev-feature" && !r.developmentChanges) || ((id == "quick-code" || id == "quick-document") && !r.quickChanges) {
		return a, grade, domain.ErrUnsupported
	}
	return a, grade, err
}

// WithProtectedPaths adds runtime-owned restrictions without removing governance boundaries.
func WithProtectedPaths(projectPaths map[string][]string) RouterOption {
	return func(r *Router) error {
		for project, paths := range projectPaths {
			if project == "" {
				return domain.ErrInvalidRequest
			}
			for _, p := range paths {
				p = strings.TrimSuffix(p, "/")
				if !domain.ValidSourcePath(p) {
					return domain.ErrInvalidRequest
				}
				r.protected[project] = append(r.protected[project], strings.ToLower(p))
			}
		}
		return nil
	}
}
func (r *Router) protectedPath(project, p string) bool {
	p = strings.ToLower(p)
	for _, protected := range r.protected[project] {
		if p == protected || strings.HasPrefix(p, protected+"/") || strings.HasPrefix(protected, p+"/") {
			return true
		}
	}
	return false
}
func governedPath(p string) bool {
	lower := strings.ToLower(p)
	if base := path.Base(lower); base == "agents.md" || base == "skill.md" {
		return true
	}
	for _, part := range strings.Split(lower, "/") {
		if part == "skills" || part == ".github" || part == ".githooks" {
			return true
		}
	}
	return false
}

// WithQuickWorkflows is supplied only by a host assembling change verification.
func WithQuickWorkflows() RouterOption {
	return func(r *Router) error { r.quickChanges = true; return nil }
}

// WithDevelopmentWorkflows declares that the host assembled native plan checks,
// approved Blueprint activation and bounded recovery in the common RunDriver.
func WithDevelopmentWorkflows() RouterOption {
	return func(r *Router) error { r.developmentChanges = true; return nil }
}

// WithSyncedGoal is supplied only by a host assembling the durable SyncDriver.
// It changes the delivery goal, not the workflow's validation requirements.
func WithSyncedGoal() RouterOption {
	return func(r *Router) error { r.syncedGoal = true; return nil }
}

func (r *Router) supportsGoal(g domain.CompletionGoal) bool {
	return g == domain.GoalValidated || r.syncedGoal && g == domain.GoalSynced || r.remoteGoals && (g == domain.GoalPRReady || g == domain.GoalMerged)
}

// WithRemoteGoals is supplied only with the PR observation/approval drivers.
func WithRemoteGoals() RouterOption {
	return func(r *Router) error { r.remoteGoals = true; return nil }
}
