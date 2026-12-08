package candidate

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
)

// Planning freezes a proposal, never an acceptance verdict. Its envelope may be
// valid while its Blueprint/Frame schema is invalid; the artifact gate decides.
func (c *Collector) capturePlan(ctx context.Context, r domain.CandidateCapture, contract domain.ExecutionContract) (domain.CandidateObservation, error) {
	var empty domain.CandidateObservation
	role := slices.IndexFunc(contract.Roles, func(p domain.RolePolicy) bool { return p.Role == r.Attempt.Role })
	if contract.Workflow != "dev-feature" || r.Plan.Workflow != contract.Workflow || !slices.Contains([]domain.CompletionGoal{domain.GoalValidated, domain.GoalSynced, domain.GoalPRReady, domain.GoalMerged}, r.Run.Request.Goal) || role < 0 || contract.Roles[role].Mode != "plan" || contract.Roles[role].ReportSchema != "plan-v1" || r.Progress != nil || contract.Source != nil {
		return empty, domain.ErrUnsupported
	}
	resource := r.Resource
	if c.source == nil {
		return empty, domain.ErrUnsupported
	}
	if resource == nil || resource.Kind != "worktree" || resource.State != "present" || resource.Ownership != "exclusive" || resource.OwnerRunID != r.Run.ID || resource.WorkspaceID != r.Attempt.WorkspaceID {
		return empty, domain.ErrConflict
	}
	before, err := c.source.Inspect(ctx, *resource)
	if err != nil {
		return empty, err
	}
	if before.Dirty || len(before.Ignored) > 0 || r.Attempt.Dirty {
		return domain.CandidateObservation{Dirty: true, PlanningContext: r.PlanningContext}, nil
	}
	artifact, err := c.captureArtifact(ctx, r, "json", before.OID)
	if err != nil {
		return empty, err
	}
	after, err := c.source.Inspect(ctx, *resource)
	if err != nil {
		return empty, err
	}
	if !sameSource(before, after) || len(after.Ignored) > 0 {
		return empty, domain.ErrConflict
	}
	return artifact, nil
}
