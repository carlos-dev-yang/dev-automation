package api

import (
	"context"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// EvolutionRequest binds its ID to the explicit action (feedback, finding or
// proposal). Review and proposal payloads cannot be smuggled into a read action.
type EvolutionRequest struct {
	PublicationActivation *domain.PublicationActivationCommand `json:"publication_activation,omitempty"`
	PublicationResume     *domain.PublicationResumeCommand     `json:"publication_resume,omitempty"`
	Publication           *domain.PublicationCommand           `json:"publication,omitempty"`
	ReplayStart           *domain.ReplayStartCommand           `json:"replay_start,omitempty"`
	ReplayPlan            *domain.ReplayPlanCommand            `json:"replay_plan,omitempty"`
	AfterID               string                               `json:"after_id,omitempty"`
	Case                  *domain.CaseCommand                  `json:"case,omitempty"`
	AfterVersion          int64                                `json:"after_version,omitempty"`
	ID                    string                               `json:"id,omitempty"`
	ProjectID             string                               `json:"project_id,omitempty"`
	Review                *domain.FindingReviewCommand         `json:"review,omitempty"`
	Proposal              *domain.ImprovementProposalCommand   `json:"proposal,omitempty"`
}

func (s *Service) evolutionAdmin(ctx context.Context, action string, r *EvolutionRequest, actor string) (any, error) {
	if r == nil {
		return nil, domain.ErrInvalidRequest
	}
	if action == "publish-improvement" || action == "read-publication" || action == "activate-publication" || action == "resume-publication" {
		return s.publicationAdmin(ctx, action, r, actor)
	}
	if r.Publication != nil || r.PublicationActivation != nil || r.PublicationResume != nil {
		return nil, domain.ErrInvalidRequest
	}
	switch action {
	case "start-replay", "read-replay-execution", "collect-replay", "cancel-replay":
		return s.replayExecutionAdmin(ctx, action, r, actor)
	case "create-replay-plan", "read-replay-plan":
		return s.replayPlanAdmin(ctx, action, r, actor)
	case "create-case", "read-case", "related-cases", "prepare-replay":
		return s.caseAdmin(ctx, action, r, actor)
	}
	return s.findingAdmin(ctx, action, r, actor)
}

func (s *Service) findingAdmin(ctx context.Context, action string, r *EvolutionRequest, actor string) (any, error) {
	if r.ReplayStart != nil || r.Case != nil || r.ReplayPlan != nil || r.AfterID != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action != "finding-history" && r.AfterVersion != 0 {
		return nil, domain.ErrInvalidRequest
	}
	if action == "propose-improvement" {
		if r.ID != "" || r.Review != nil || r.Proposal == nil || strings.TrimSpace(r.ProjectID) == "" {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.ProposeImprovement(ctx, actor, r.ProjectID, *r.Proposal)
	}
	if strings.TrimSpace(r.ID) == "" || len(r.ID) > 256 || r.ProjectID != "" || r.Proposal != nil || (action != "review-finding" && r.Review != nil) {
		return nil, domain.ErrInvalidRequest
	}
	switch action {
	case "finding-history":
		return s.kernel.ReadFindingHistory(ctx, actor, r.ID, r.AfterVersion)
	case "triage-feedback":
		return s.kernel.TriageFeedback(ctx, actor, r.ID)
	case "read-finding":
		return s.kernel.ReadEvolutionFinding(ctx, actor, r.ID)
	case "read-proposal":
		return s.kernel.ReadImprovementProposal(ctx, actor, r.ID)
	case "review-finding":
		if r.Review == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.ReviewEvolutionFinding(ctx, actor, r.ID, *r.Review)
	default:
		return nil, domain.ErrUnsupported
	}
}
