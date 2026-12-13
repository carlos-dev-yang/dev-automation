package api

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"path/filepath"
)

type GoalProposalRequest struct {
	ReplyTo   string `json:"reply_to,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	ProbeKey  string `json:"probe_key,omitempty"`
	ProjectID string `json:"project_id"`
	Text      string `json:"text"`
}
type AdminRequest struct {
	GoalProposal           *GoalProposalRequest               `json:"goal_proposal,omitempty"`
	ChannelReply           *ChannelReplyRequest               `json:"channel_reply,omitempty"`
	ChannelDelivery        *ChannelDeliveryRequest            `json:"channel_delivery,omitempty"`
	ChannelControl         *domain.ChannelControlRequest      `json:"channel_control,omitempty"`
	ChannelBinding         *domain.ChannelBindingCommand      `json:"channel_binding,omitempty"`
	ChannelIdentity        *domain.ChannelIdentity            `json:"channel_identity,omitempty"`
	ChannelGoal            *domain.ChannelGoalRequest         `json:"channel_goal,omitempty"`
	ProtectionObserve      *domain.ProtectionObserveCommand   `json:"protection_observe,omitempty"`
	ProtectionObservation  *domain.ProtectionObservationQuery `json:"protection_observation,omitempty"`
	IntegrationPolicy      *domain.IntegrationPolicyCommand   `json:"integration_policy,omitempty"`
	IntegrationPolicyQuery *domain.IntegrationPolicyQuery     `json:"integration_policy_query,omitempty"`
	PRRepository           *domain.PRRepositoryRegistration   `json:"pr_repository,omitempty"`
	Evolution              *EvolutionRequest                  `json:"evolution,omitempty"`
	SyncRemote             *domain.SyncRemoteRegistration     `json:"sync_remote,omitempty"`
	SchemaVersion          string                             `json:"schema_version"`
	Project                *domain.ProjectRegistration        `json:"project,omitempty"`
	Activation             *domain.ActivationRequest          `json:"activation,omitempty"`
	Settings               *domain.SettingsSnapshot           `json:"settings,omitempty"`
	Skills                 []skillset.PackageFile             `json:"skills,omitempty"`
}
type ManagedOption func(*Service)

func WithAdministration(evidence ports.EvidenceStore, workspaceRoot string) ManagedOption {
	return func(s *Service) { s.adminEvidence = evidence; s.workspaceRoot = workspaceRoot }
}
func (s *Service) Admin(ctx context.Context, action string, req AdminRequest, p Principal) (any, error) {
	if p.Actor == "" || p.AttemptToken != "" {
		return nil, domain.ErrUnauthorized
	}
	if s.kernel == nil {
		return nil, ErrKernelUnavailable
	}
	if err := s.kernel.AuthorizeOperator(p.Actor); err != nil {
		return nil, err
	}
	if s.adminEvidence == nil {
		return nil, domain.ErrUnsupported
	}
	if !validAdminPayload(req) {
		return nil, domain.ErrInvalidRequest
	}
	switch action {
	case "propose-goal", "read-chat":
		if req.GoalProposal == nil {
			return nil, domain.ErrInvalidRequest
		}
		q := req.GoalProposal
		if action == "read-chat" {
			return s.kernel.ReadChat(ctx, p.Actor, q.ProjectID, q.RequestID)
		}
		key := q.RequestID
		if key == "" {
			key = q.ProbeKey
		}
		return s.kernel.Chat(ctx, p.Actor, q.ProjectID, "api", key, q.ReplyTo, q.Text)
	case "read-channel-reply", "channel-reply-history", "dispatch-channel-reply", "recover-channel-reply", "cancel-channel-reply":
		return s.channelReplyAdmin(ctx, action, req.ChannelReply, p.Actor)
	case "prepare-channel-delivery", "read-channel-delivery", "dispatch-channel-delivery", "begin-channel-delivery", "record-channel-delivery", "recover-channel-delivery", "cancel-channel-delivery":
		return s.channelDeliveryAdmin(ctx, action, req.ChannelDelivery, p.Actor)
	case "set-channel-binding", "read-channel-binding", "receive-channel-goal", "receive-channel-control":
		return s.channelAdmin(ctx, action, req, p.Actor)
	case "observe-protection", "read-protection":
		return s.protectionAdmin(ctx, action, req, p.Actor)
	case "set-integration-policy", "read-integration-policy":
		return s.integrationPolicyAdmin(ctx, action, req, p.Actor)
	case "activate-publication", "resume-publication", "publish-improvement", "read-publication", "triage-feedback", "review-finding", "read-finding", "finding-history", "propose-improvement", "read-proposal", "create-case", "read-case", "related-cases", "prepare-replay", "create-replay-plan", "read-replay-plan", "start-replay", "read-replay-execution", "collect-replay", "cancel-replay":
		return s.evolutionAdmin(ctx, action, req.Evolution, p.Actor)
	case "register-pr-repository", "register-sync-remote":
		return s.registerRemote(ctx, action, req, p.Actor)
	case "register-project":
		return s.registerProjectAdmin(ctx, req, p.Actor)
	case "activate":
		if req.Activation == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.ActivateTrustSource(ctx, p.Actor, *req.Activation)
	case "import-skills":
		if len(req.Skills) == 0 {
			return nil, domain.ErrInvalidRequest
		}
		catalog, err := skillset.LoadPackage(ctx, req.Skills)
		if err != nil {
			return nil, err
		}
		return catalog.SaveSnapshot(ctx, s.adminEvidence)
	case "import-settings":
		return s.importSettings(ctx, req.Settings)
	default:
		return nil, domain.ErrUnsupported
	}
}

func validAdminPayload(req AdminRequest) bool {
	count := 0
	for _, present := range []bool{req.GoalProposal != nil, req.ChannelReply != nil, req.ChannelDelivery != nil, req.ChannelControl != nil, req.ChannelBinding != nil, req.ChannelIdentity != nil, req.ChannelGoal != nil, req.ProtectionObserve != nil, req.ProtectionObservation != nil, req.IntegrationPolicy != nil, req.IntegrationPolicyQuery != nil, req.PRRepository != nil, req.Evolution != nil, req.SyncRemote != nil, req.Project != nil, req.Activation != nil, req.Settings != nil, len(req.Skills) > 0} {
		if present {
			count++
		}
	}
	return req.SchemaVersion == "v2" && count == 1
}

func (s *Service) registerRemote(ctx context.Context, action string, req AdminRequest, actor string) (any, error) {
	if action == "register-pr-repository" {
		if req.PRRepository == nil {
			return nil, domain.ErrInvalidRequest
		}
		return s.kernel.RegisterPRRepository(ctx, actor, *req.PRRepository)
	}
	if req.SyncRemote == nil {
		return nil, domain.ErrInvalidRequest
	}
	return s.kernel.RegisterSyncRemote(ctx, actor, *req.SyncRemote)
}

func (s *Service) registerProjectAdmin(ctx context.Context, req AdminRequest, actor string) (any, error) {
	if req.Project == nil || s.workspaceRoot == "" {
		return nil, domain.ErrInvalidRequest
	}
	registration := *req.Project
	// Only the configured workspace provider can allocate project workspaces.
	if registration.WorkspaceRoot != "" && filepath.Clean(registration.WorkspaceRoot) != s.workspaceRoot {
		return nil, domain.ErrUnsupported
	}
	registration.WorkspaceRoot = s.workspaceRoot
	return s.kernel.RegisterProject(ctx, actor, registration)
}

func (s *Service) importSettings(ctx context.Context, settings *domain.SettingsSnapshot) (any, error) {
	if settings == nil {
		return nil, domain.ErrInvalidRequest
	}
	if err := s.kernel.PinDecisions(ctx, settings); err != nil {
		return nil, err
	}
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	for _, w := range settings.Workflows {
		if err := workflow.ValidateSettings(w); err != nil {
			return nil, err
		}
	}
	raw, err := domain.EncodeStrict(settings)
	if err != nil {
		return nil, err
	}
	staged, err := s.adminEvidence.Stage(ctx, bytes.NewReader(raw), 1<<20)
	if err != nil {
		return nil, err
	}
	return s.adminEvidence.Finalize(ctx, staged)
}
