package domain

import "strings"

// ImprovementRequest is an owner's intent. The kernel resolves its immutable
// proposal and current finding versions before creating an authorization.
type ImprovementRequest struct {
	ProposalID string `json:"proposal_id"`
	Reason     string `json:"reason"`
}

func (r ImprovementRequest) Valid() bool {
	return validEvolutionText(r.ProposalID, 256) && validEvolutionText(r.Reason, 4096)
}

// ImprovementAuthorization is stored separately from caller-supplied intake.
// It authorizes bounded candidate work, not publication or runtime activation.
type ImprovementAuthorization struct {
	Proposal ImprovementProposal `json:"proposal"`
}

func (a ImprovementAuthorization) ValidFor(r IntakeRequest) bool {
	p := a.Proposal
	if r.Improvement == nil || !r.Improvement.Valid() || r.BudgetParent == nil || !r.BudgetParent.Valid() || r.Goal != GoalValidated || r.Routing == nil || !r.Routing.Valid() || !r.Routing.RiskReviewed || p.ID != r.Improvement.ProposalID || p.Actor != r.Actor || p.ProjectID == "" || p.Status != "proposed" || p.Command.Validate() != nil {
		return false
	}
	task := r.Routing.Assessment
	if task.Intent != "code" || !task.RequirementsClear || len(task.RiskFlags) > 0 || len(task.Paths) == 0 || len(task.Paths) > 64 || (p.Command.Kind == "control" && task.SingleSlice) {
		return false
	}
	for _, file := range task.Paths {
		if p.Command.Kind == "skill" && !strings.HasPrefix(file, "skills/") {
			return false
		}
		within := false
		for _, root := range p.Command.Paths {
			within = within || file == root || strings.HasPrefix(file, root+"/")
		}
		if !within {
			return false
		}
	}
	return true
}

func (r Run) ValidImprovement() bool {
	if r.Request.Improvement == nil {
		return r.Improvement == nil
	}
	return r.Improvement != nil && r.Improvement.ValidFor(r.Request) && r.ParentRunID == r.Request.BudgetParent.RunID
}

func (r Run) CheckImprovementBudget(limit int64) error {
	if r.Improvement != nil && limit > r.Improvement.Proposal.Command.MaxCalls {
		return ErrInvalidRequest
	}
	return nil
}
