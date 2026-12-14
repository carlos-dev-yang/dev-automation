package api

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"slices"
)

type UserGoal struct {
	ChatID       string                     `json:"chat_id,omitempty"`
	ReplyTo      string                     `json:"reply_to,omitempty"`
	Approve      bool                       `json:"approve,omitempty"`
	Improvement  *domain.ImprovementRequest `json:"improvement,omitempty"`
	BudgetParent *domain.BudgetParent       `json:"budget_parent,omitempty"`
	Routing      *domain.RoutingRequest     `json:"routing,omitempty"`
	Source       string                     `json:"source"`
	ExternalKey  string                     `json:"external_key"`
	RepoID       string                     `json:"repo_id"`
	Text         string                     `json:"text"`
	Payload      string                     `json:"payload"`
	Attachments  []domain.Attachment        `json:"attachments"`
	Goal         domain.CompletionGoal      `json:"goal"`
}
type RunReceipt struct {
	RunID   domain.RunID     `json:"run_id"`
	Status  domain.RunStatus `json:"status"`
	Version int64            `json:"version"`
}
type DecisionView struct {
	ID          string                 `json:"id"`
	Details     domain.DecisionDetails `json:"details"`
	ProgressRef string                 `json:"progress_ref"`
}
type CleanupView struct {
	Status         string `json:"status"`
	Blocker        string `json:"blocker"`
	Version        int64  `json:"version"`
	NextEligibleAt int64  `json:"next_eligible_at"`
	CompletedAt    int64  `json:"completed_at"`
}
type RunStatus struct {
	SkillReview     *domain.EvolutionFinding `json:"skill_review,omitempty"`
	ActivationBlock *domain.PreparationBlock `json:"activation_block,omitempty"`
	RecoveryBlock   *domain.PreparationBlock `json:"recovery_block,omitempty"`
	GateFailure     *domain.GateFailure      `json:"gate_failure,omitempty"`
	Run             domain.Run               `json:"run"`
	Decision        *DecisionView            `json:"decision,omitempty"`
	Cleanup         *CleanupView             `json:"cleanup,omitempty"`
}
type ControlRequest struct {
	ScopeConfirmed   bool                             `json:"scope_confirmed,omitempty"`
	RemoteRetry      *domain.RemoteRetryCommand       `json:"remote_retry,omitempty"`
	PlanningRetry    *domain.PlanningRetryCommand     `json:"planning_retry,omitempty"`
	PRMerge          *domain.AcceptancePublishCommand `json:"pr_merge,omitempty"`
	Events           *domain.RunEventQuery            `json:"events,omitempty"`
	CheckCoverage    *domain.CheckCoverageCommand     `json:"check_coverage,omitempty"`
	CheckObservation *domain.CheckObservationQuery    `json:"check_observation,omitempty"`
	Acceptance       *domain.AcceptancePublishCommand `json:"acceptance,omitempty"`
	PRCreate         *domain.PRCreateCommand          `json:"pr_create,omitempty"`
	PRObserve        *domain.PRObserveCommand         `json:"pr_observe,omitempty"`
	PRHistory        *domain.PRHistoryQuery           `json:"pr_history,omitempty"`
	Reobserve        *domain.ReobserveCommand         `json:"reobserve,omitempty"`
	Sync             *domain.SyncCommand              `json:"sync,omitempty"`
	Development      *domain.DevelopmentCommand       `json:"development,omitempty"`
	LocalIntegration *domain.LocalIntegrationCommand  `json:"local_integration,omitempty"`
	CleanupRetry     *domain.CleanupRetryCommand      `json:"cleanup_retry,omitempty"`
	BudgetGrant      *domain.BudgetGrantCommand       `json:"budget_grant,omitempty"`
	SchemaVersion    string                           `json:"schema_version"`
	RunID            domain.RunID                     `json:"run_id"`
	DecisionID       string                           `json:"decision_id,omitempty"`
	Version          int64                            `json:"version,omitempty"`
	Answer           string                           `json:"answer,omitempty"`
}

func NewManaged(service *kernel.Service, wake func(), options ...ManagedOption) *Service {
	s := &Service{kernel: service, wake: wake}
	for _, option := range options {
		option(s)
	}
	return s
}
func (s *Service) signal() {
	if s.wake != nil {
		s.wake()
	}
}
func (s *Service) invokeManaged(ctx context.Context, command string, req Request, p Principal) (any, error) {
	if p.Actor == "" || p.AttemptToken != "" {
		return nil, domain.ErrUnauthorized
	}
	switch command {
	case "report":
		return s.reportFeedback(ctx, req, p)
	case "submit":
		if req.CommandID == "" || req.ProjectID == "" || req.Read != nil || req.Guide != nil {
			return nil, domain.ErrInvalidRequest
		}
		var body UserGoal
		if err := domain.DecodeStrict(req.Payload, &body); err != nil {
			return nil, err
		}
		if body.ChatID != "" {
			if body.Text != "" || body.Goal != "" || body.Routing != nil || body.ReplyTo != "" {
				return nil, domain.ErrInvalidRequest
			}
			r, e := s.kernel.SubmitChat(ctx, p.Actor, req.ProjectID, body.ChatID, body.Approve)
			if e != nil {
				return nil, e
			}
			s.signal()
			return RunReceipt{r.ID, r.Status, r.Version}, nil
		}
		if body.Goal == "" {
			return s.kernel.Chat(ctx, p.Actor, req.ProjectID, "api", req.CommandID, body.ReplyTo, body.Text)
		}
		run, err := s.kernel.Submit(ctx, domain.IntakeRequest{Improvement: body.Improvement, BudgetParent: body.BudgetParent, Routing: body.Routing, Actor: p.Actor, ProjectID: req.ProjectID, RepoID: body.RepoID, Source: body.Source, ExternalKey: body.ExternalKey, Text: body.Text, Payload: body.Payload, Attachments: body.Attachments, Goal: body.Goal})
		if err != nil {
			return nil, err
		}
		s.signal()
		return RunReceipt{run.ID, run.Status, run.Version}, nil
	case "read":
		return s.readManaged(ctx, req, p)
	default:
		return nil, domain.ErrUnsupported
	}
}
func (s *Service) readManaged(ctx context.Context, req Request, p Principal) (any, error) {
	if req.Read != nil && req.Read.ResourceType == "feedback" {
		return s.readFeedback(ctx, req, p)
	}
	if req.Read != nil && req.Read.FeedbackID != "" {
		return nil, domain.ErrInvalidRequest
	}
	if req.Read == nil || req.Guide != nil || len(req.Payload) > 0 || req.Read.RunID == "" || !slices.Contains([]string{"calls", "run", "result", "usage", "budget", "supervision"}, req.Read.ResourceType) || req.Read.Guide != nil || req.Read.SkillID != "" || req.Read.Path != "" || req.Read.BundleID != "" {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.status(ctx, req.Read.RunID, p.Actor)
	if err != nil {
		return nil, err
	}
	if req.ProjectID != "" && result.Run.Request.ProjectID != req.ProjectID {
		return nil, domain.ErrConflict
	}
	if req.Read.ResourceType == "supervision" {
		return s.kernel.ReadSupervision(ctx, req.Read.RunID, p.Actor)
	}
	if req.Read.ResourceType == "budget" {
		return s.kernel.ReadRunBudget(ctx, req.Read.RunID, p.Actor)
	}
	if req.Read.ResourceType == "calls" {
		return s.kernel.RunLedger(ctx, req.Read.RunID, p.Actor)
	}
	if req.Read.ResourceType == "usage" {
		return s.kernel.ReadUsage(ctx, req.Read.RunID, p.Actor)
	}
	if req.Read.ResourceType == "result" {
		if result.Run.Request.Goal == domain.GoalValidated || result.Run.Request.Goal == domain.GoalSynced {
			return s.kernel.ReadValidatedResult(ctx, req.Read.RunID, p.Actor)
		}
		return s.kernel.ReadAnswer(ctx, req.Read.RunID, p.Actor)
	}
	return result, nil
}

func (s *Service) status(ctx context.Context, id domain.RunID, actor string) (RunStatus, error) {
	inspected, err := s.kernel.InspectRun(ctx, id, actor)
	if err != nil {
		return RunStatus{}, err
	}
	result := RunStatus{Run: inspected.Run, GateFailure: inspected.GateFailure, RecoveryBlock: inspected.RecoveryBlock, ActivationBlock: inspected.ActivationBlock}
	result.SkillReview = inspected.SkillReview
	if d := inspected.Decision; d != nil {
		result.Decision = &DecisionView{d.ID, d.Details, d.ProgressRef}
	}
	if f := inspected.Finalization; f != nil {
		result.Cleanup = &CleanupView{f.Status, f.Blocker, f.Version, f.NextEligibleAt, f.CompletedAt}
	}
	return result, nil
}
func (s *Service) Control(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if err := s.validateControl(action, req, p); err != nil {
		return nil, err
	}
	switch action {
	case "retry_remote", "remote_retry_history":
		return s.remoteRetryControl(ctx, action, req, p)
	case "retry_planning":
		return s.retryPlanning(ctx, req, p)
	case "events":
		return s.runEventsControl(ctx, req, p)
	case "observe_checks", "observe_server_checks", "check_observation":
		return s.checkCoverageControl(ctx, action, req, p)
	case "accept_pr_ready", "merge_pr", "merge_status", "cancel_merge":
		return s.mergeControl(ctx, action, req, p)
	case "publish_acceptance", "acceptance_status", "cancel_acceptance":
		return s.acceptanceControl(ctx, action, req, p)
	case "create_pr", "pr_creation_status", "cancel_pr_creation", "observe_pr", "pr_history":
		return s.prControl(ctx, action, req, p)
	case "observe_merge", "observe_acceptance", "observe_sync", "observe_integration", "observe_pr_creation":
		return s.reobserveControl(ctx, action, req, p)
	case "sync", "sync_status", "cancel_sync":
		return s.syncControl(ctx, action, req, p)
	case "blueprint_review", "approve_blueprint":
		return s.developmentControl(ctx, action, req, p)
	case "integrate_local", "integration_status", "cancel_integration":
		return s.localIntegrationControl(ctx, action, req, p)
	case "retry_recovery":
		return s.retryRecovery(ctx, req, p)
	case "retry_cleanup":
		return s.retryCleanup(ctx, req, p)
	case "grant_budget":
		return s.grantBudget(ctx, req, p)
	case "resume_budget":
		return s.resumeBudget(ctx, req, p)
	case "resume_skill_review":
		return s.resumeSkillReview(ctx, req, p)
	default:
		return s.basicControl(ctx, action, req, p)
	}
}

func (s *Service) basicControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	switch action {
	case "status":
		if req.DecisionID != "" || req.Answer != "" || req.Version != 0 {
			return nil, domain.ErrInvalidRequest
		}
		return s.status(ctx, req.RunID, p.Actor)
	case "pause", "cancel_archive", "cancel_discard", "checkpoint", "resume_checkpoint", "publish_checkpoint":
		if req.DecisionID != "" || req.Answer != "" {
			return nil, domain.ErrInvalidRequest
		}
		result, err := s.kernel.ControlCheckpoint(ctx, req.RunID, p.Actor, action, req.Version, req.Sync)
		if err == nil {
			s.signal()
		}
		return result, err
	case "cancel":
		if req.DecisionID != "" || req.Answer != "" || req.Version != 0 {
			return nil, domain.ErrInvalidRequest
		}
		if err := s.kernel.Cancel(ctx, req.RunID, p.Actor); err != nil {
			return nil, err
		}
	case "answer":
		if err := s.answerDecision(ctx, req, p); err != nil {
			return nil, err
		}
	default:
		return nil, domain.ErrUnsupported
	}
	s.signal()
	return s.status(ctx, req.RunID, p.Actor)
}

func (s *Service) answerDecision(ctx context.Context, req ControlRequest, p Principal) error {
	state, err := s.status(ctx, req.RunID, p.Actor)
	if err != nil {
		return err
	}
	if state.Decision == nil || state.Decision.ID != req.DecisionID || req.Version <= 0 || req.Answer == "" {
		return domain.ErrConflict
	}
	if req.ScopeConfirmed {
		return s.kernel.AnswerWithinScope(ctx, req.DecisionID, p.Actor, req.Version, req.Answer)
	}
	return s.kernel.AnswerDecision(ctx, req.DecisionID, p.Actor, req.Version, req.Answer)
}

func (s *Service) grantBudget(ctx context.Context, req ControlRequest, p Principal) (any, error) {
	if req.BudgetGrant == nil || req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	return s.kernel.GrantRunBudget(ctx, req.RunID, p.Actor, *req.BudgetGrant)
}

func (s *Service) resumeBudget(ctx context.Context, req ControlRequest, p Principal) (any, error) {
	if req.DecisionID != "" || req.Answer != "" || req.Version <= 0 {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.ResumeBudgetRun(ctx, req.RunID, p.Actor, req.Version)
	if err != nil {
		return nil, err
	}
	s.signal()
	return result, nil
}

func (s *Service) resumeSkillReview(ctx context.Context, req ControlRequest, p Principal) (any, error) {
	if req.DecisionID != "" || req.Answer != "" || req.Version <= 0 {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.ResumeSkillReviewRun(ctx, req.RunID, p.Actor, req.Version)
	if err != nil {
		return nil, err
	}
	s.signal()
	return result, nil
}

func (s *Service) retryCleanup(ctx context.Context, req ControlRequest, p Principal) (any, error) {
	if req.CleanupRetry == nil || req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.RetryFinalization(ctx, req.RunID, p.Actor, *req.CleanupRetry)
	if err != nil {
		return nil, err
	}
	s.signal()
	return result, nil
}

func validateControlPayload(action string, req ControlRequest) error {
	if action != "retry_remote" && req.RemoteRetry != nil {
		return domain.ErrInvalidRequest
	}
	if action != "retry_planning" && req.PlanningRetry != nil {
		return domain.ErrInvalidRequest
	}
	if action != "events" && req.Events != nil {
		return domain.ErrInvalidRequest
	}
	if err := validateRemoteControlPayload(action, req); err != nil {
		return err
	}
	if action != "approve_blueprint" && req.Development != nil {
		return domain.ErrInvalidRequest
	}
	if action != "integrate_local" && req.LocalIntegration != nil {
		return domain.ErrInvalidRequest
	}
	if action != "grant_budget" && req.BudgetGrant != nil {
		return domain.ErrInvalidRequest
	}
	if action != "retry_cleanup" && req.CleanupRetry != nil {
		return domain.ErrInvalidRequest
	}
	return nil
}

func (s *Service) developmentControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "blueprint_review" {
		return s.kernel.ReadDevelopmentReview(ctx, req.RunID, p.Actor)
	}
	if req.Development == nil {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.ActivateDevelopment(ctx, req.RunID, p.Actor, *req.Development)
	if err == nil {
		s.signal()
	}
	return result, err
}

func (s *Service) localIntegrationControl(ctx context.Context, action string, req ControlRequest, p Principal) (any, error) {
	if action == "cancel_integration" {
		if req.DecisionID != "" || req.Answer != "" || req.Version <= 0 {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.CancelLocalIntegration(ctx, req.RunID, p.Actor, req.Version)
	}
	if req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if action == "integration_status" {
		return s.kernel.ReadLocalIntegration(ctx, req.RunID, p.Actor)
	}
	if req.LocalIntegration == nil {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.RequestLocalIntegration(ctx, req.RunID, p.Actor, *req.LocalIntegration)
	if err == nil {
		s.signal()
	}
	return result, err
}

func (s *Service) retryRecovery(ctx context.Context, req ControlRequest, p Principal) (any, error) {
	if req.Version <= 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	if err := s.kernel.RetryDevelopmentRecovery(ctx, req.RunID, p.Actor, req.Version); err != nil {
		return nil, err
	}
	s.signal()
	return s.status(ctx, req.RunID, p.Actor)
}

func validateControlEnvelope(req ControlRequest) error {
	if req.SchemaVersion != "v2" || req.RunID == "" {
		return domain.ErrInvalidRequest
	}
	return nil
}

func (s *Service) validateControl(action string, req ControlRequest, p Principal) error {
	if p.Actor == "" || p.AttemptToken != "" {
		return domain.ErrUnauthorized
	}
	if err := validateControlEnvelope(req); err != nil {
		return err
	}
	if s.kernel == nil {
		return ErrKernelUnavailable
	}
	if err := validateControlPayload(action, req); err != nil {
		return err
	}
	return nil
}

func validateRemoteControlPayload(action string, req ControlRequest) error {
	if action != "merge_pr" && action != "accept_pr_ready" && req.PRMerge != nil {
		return domain.ErrInvalidRequest
	}
	if action != "observe_checks" && action != "observe_server_checks" && req.CheckCoverage != nil || action != "check_observation" && req.CheckObservation != nil {
		return domain.ErrInvalidRequest
	}
	if action != "publish_acceptance" && req.Acceptance != nil {
		return domain.ErrInvalidRequest
	}
	if action != "create_pr" && req.PRCreate != nil {
		return domain.ErrInvalidRequest
	}
	if action != "observe_pr" && req.PRObserve != nil || action != "pr_history" && req.PRHistory != nil {
		return domain.ErrInvalidRequest
	}
	if action != "observe_sync" && action != "observe_integration" && action != "observe_pr_creation" && action != "observe_acceptance" && action != "observe_merge" && req.Reobserve != nil {
		return domain.ErrInvalidRequest
	}
	if action != "publish_checkpoint" && action != "resume_checkpoint" && action != "sync" && req.Sync != nil {
		return domain.ErrInvalidRequest
	}
	return nil
}

func (s *Service) retryPlanning(ctx context.Context, req ControlRequest, p Principal) (any, error) {
	if req.PlanningRetry == nil || req.Version != 0 || req.DecisionID != "" || req.Answer != "" {
		return nil, domain.ErrInvalidRequest
	}
	result, err := s.kernel.RetryPlanning(ctx, req.RunID, p.Actor, *req.PlanningRetry)
	if err == nil {
		s.signal()
	}
	return result, err
}
