package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
	"strings"
)

func validDecision(d domain.ChatDecision) bool {
	if strings.TrimSpace(d.Message) == "" || strings.TrimSpace(d.Reason) == "" || !slices.Contains([]string{"low", "high"}, d.Risk) || !slices.Contains([]string{"single", "multiple"}, d.Size) {
		return false
	}
	switch d.Action {
	case "answer", "question", "external":
		return (d.Tier == "" || d.Tier == domain.Light) && d.Review == "" && d.Design == ""
	case "read":
		return (d.Tier.Family() == "READ" || d.Tier.Family() == "ANALYSIS") && d.Design == "" && d.Review == ""
	case "work":
		return d.Tier.Family() == "WORK" && d.Review.Family() == "REVIEW" && (d.Design.Family() == "DESIGN" || d.Size == "single" && d.Design == "")
	}
	return false
}
func (s *Service) chatProposal(ctx context.Context, t domain.ChatTurn, text string) (domain.GoalProposal, error) {
	b := t.Binding
	p := domain.GoalProposal{Text: text, Workflow: "inquiry", Goal: domain.GoalAnswer, Routing: domain.RoutingRequest{Grade: b.Tier.Grade(), Assessment: domain.TaskAssessment{Intent: "inquiry", RequirementsClear: true, Paths: []string{}, RiskFlags: []string{}}}}
	policy, err := s.chatPolicy(ctx, t.Sources)
	if err != nil {
		return p, err
	}
	for _, tier := range []domain.Tier{b.Tier, b.Review, b.Design} {
		if tier != "" && policy.Tiers[tier].Model == "" {
			return p, domain.ErrUnsupported
		}
	}
	if t.Decision.Action == "work" {
		if err = s.chatScope(ctx, t, &p); err != nil {
			return p, err
		}
	}
	p, err = s.proposalProfile(ctx, t.Project, p, t.Sources, &b)
	if err == nil && p.SettingsSnapshot == nil {
		return p, domain.ErrUnsupported
	}
	return p, err
}
func (s *Service) chatScope(ctx context.Context, t domain.ChatTurn, p *domain.GoalProposal) error {
	var project domain.Project
	err := s.store.Transact(ctx, func(tx ports.StateTx) error { var e error; project, e = tx.ReadProject(ctx, t.Project); return e })
	if err != nil {
		return err
	}
	explorer, ok := s.projectInspector.(interface {
		ExploreGoal(context.Context, domain.Project, string) (domain.ScopeReview, error)
	})
	if !ok {
		return domain.ErrUnsupported
	}
	scope, err := explorer.ExploreGoal(ctx, project, p.Text)
	if err != nil {
		return err
	}
	if scope.OID == "" || len(scope.Paths) == 0 {
		return domain.ErrUnsupported
	}
	single := t.Decision.Size == "single" && len(scope.Paths) == 1
	if !single && t.Binding.Design == "" {
		return domain.ErrUnsupported
	}
	if t.Decision.Risk == "high" || scope.Cost == "high" {
		scope.Cost = "high"
		scope.Verification = "deep"
		if t.Binding.Review.Grade() != "deep" {
			return domain.ErrUnsupported
		}
	}
	p.Exploration = &scope
	p.Routing.Scope = &scope
	p.NeedsConfirmation = true
	p.Question = "로컬 후보 변경 범위를 확인해 주세요. " + strings.Join(scope.Paths, ", ")
	p.Goal = domain.GoalValidated
	p.Routing.Assessment.Intent = "code"
	p.Routing.Assessment.SingleSlice = single
	p.Routing.Assessment.Paths = scope.Paths
	return nil
}
func (s *Service) SubmitChat(ctx context.Context, actor, project, id string, approved bool) (domain.Run, error) {
	var r domain.Run
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		t, err := tx.ReadChat(ctx, id)
		if err != nil {
			return err
		}
		if t.Actor != actor || t.Project != project || t.Source != "api" || t.Proposal == nil || !approved {
			return domain.ErrUnauthorized
		}
		if t.Run != "" {
			r, err = tx.ReadRun(ctx, t.Run)
			return err
		}
		return s.admitChat(ctx, tx, t, &r, nil)
	})
	return r, err
}
func (s *Service) admitChat(ctx context.Context, tx ports.StateTx, t domain.ChatTurn, r *domain.Run, channel *domain.IntakeRequest) error {
	if t.Status != "proposed" || t.Proposal == nil {
		return domain.ErrConflict
	}
	if err := s.chatAllowed(ctx, tx, t.Project, &t.Binding); err != nil {
		return err
	}
	h, err := s.executionHistory(ctx, tx, t)
	if err != nil {
		return err
	}
	p := t.Proposal
	text := strings.Join(h.Users, "\n")
	if text != p.Text {
		return domain.ErrConflict
	}
	project, err := tx.ReadProject(ctx, t.Project)
	if err != nil {
		return err
	}
	p.Routing.RiskReviewed = p.Goal == domain.GoalValidated
	req := domain.IntakeRequest{Chat: &t.Binding, Actor: t.Actor, Source: "chat", ProjectID: t.Project, RepoID: project.RepoID, ExternalKey: t.Binding.ID, Text: text, Goal: p.Goal, Routing: &p.Routing}
	if channel != nil {
		req.Source = channel.Source
		req.ExternalKey = channel.ExternalKey
		req.Payload = channel.Payload
		req.Attachments = channel.Attachments
	}
	if err = req.Validate(); err != nil {
		return err
	}
	*r, err = s.submitAdmittedRun(ctx, tx, req, t.Sources)
	if err != nil {
		return err
	}
	if r.Request.Chat == nil {
		return domain.ErrConflict
	}
	t.Status = "submitted"
	t.Run = r.ID
	return tx.WriteChat(ctx, t, 2)
}
