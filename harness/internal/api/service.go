package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"time"
	"unicode/utf8"
)

var ErrKernelUnavailable = errors.New("kernel_unavailable")

type Principal struct{ Actor, AttemptToken string }
type GuideRequest struct {
	Role               string   `json:"role"`
	Stage              string   `json:"stage"`
	Stack              string   `json:"stack"`
	ServiceType        string   `json:"service_type"`
	Channel            string   `json:"channel"`
	RequiredIDs        []string `json:"required_ids"`
	ContextBudgetBytes int      `json:"context_budget_bytes"`
	AutoSelect         bool     `json:"auto_select"`
}

func (g GuideRequest) Query(project string) skillset.Query {
	return skillset.Query{Role: g.Role, Stage: g.Stage, Project: project, Stack: g.Stack, ServiceType: g.ServiceType, Channel: g.Channel, RequiredIDs: g.RequiredIDs, ContextBudgetBytes: g.ContextBudgetBytes, AutoSelect: g.AutoSelect}
}

type ReadRequest struct {
	Offset       int           `json:"offset,omitempty"`
	Limit        int           `json:"limit,omitempty"`
	Reason       string        `json:"reason,omitempty"`
	FeedbackID   string        `json:"feedback_id,omitempty"`
	RunID        domain.RunID  `json:"run_id,omitempty"`
	ResourceType string        `json:"resource_type"`
	SkillID      string        `json:"skill_id"`
	Path         string        `json:"path"`
	BundleID     string        `json:"bundle_id"`
	Guide        *GuideRequest `json:"guide,omitempty"`
}
type Request struct {
	SchemaVersion string          `json:"schema_version"`
	CommandID     string          `json:"command_id"`
	ProjectID     string          `json:"project_id"`
	Guide         *GuideRequest   `json:"guide,omitempty"`
	Read          *ReadRequest    `json:"read,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
}
type Fault struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (f *Fault) Error() string { return f.Code + ": " + f.Message }

type Response struct {
	SchemaVersion string `json:"schema_version"`
	CommandID     string `json:"command_id,omitempty"`
	Result        any    `json:"result,omitempty"`
	Error         *Fault `json:"error,omitempty"`
}
type GuideResult struct {
	Preview bool            `json:"preview"`
	Bundle  skillset.Bundle `json:"bundle"`
}
type CatalogEntry struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Status      string   `json:"status"`
	Version     string   `json:"version"`
	Roles       []string `json:"roles"`
	Scopes      []string `json:"scopes"`
}
type Service struct {
	channelReply    ports.ChannelReplyDispatcher
	channelDelivery ports.ChannelDeliveryDispatcher
	advisoryWait    time.Duration
	workerEvidence  ports.EvidenceStore
	adminEvidence   ports.EvidenceStore
	workspaceRoot   string
	catalog         *skillset.Catalog
	kernel          *kernel.Service
	wake            func()
}

func NewPreview(catalog *skillset.Catalog) *Service { return &Service{catalog: catalog} }
func (s *Service) Invoke(ctx context.Context, command string, req Request, principal Principal) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.SchemaVersion != "v2" {
		return nil, domain.ErrInvalidRequest
	}
	if (principal.Actor == "") == (principal.AttemptToken == "") {
		return nil, domain.ErrUnauthorized
	}
	if s.kernel != nil {
		if principal.AttemptToken != "" {
			return s.invokeWorker(ctx, command, req, principal)
		}
		return s.invokeManaged(ctx, command, req, principal)
	}
	// A transport-authenticated worker cannot downgrade to standalone preview through request fields.
	if principal.AttemptToken != "" {
		return nil, ErrKernelUnavailable
	}
	switch command {
	case "guide":
		if s.catalog == nil {
			return nil, ErrKernelUnavailable
		}
		if req.Guide == nil || req.Read != nil || len(req.Payload) > 0 {
			return nil, domain.ErrInvalidRequest
		}
		bundle, err := s.catalog.Select(req.Guide.Query(req.ProjectID))
		if err != nil {
			return nil, err
		}
		return GuideResult{Preview: true, Bundle: bundle}, nil
	case "read":
		return s.read(req)
	case "check", "submit", "report":
		return nil, ErrKernelUnavailable
	default:
		return nil, domain.ErrUnsupported
	}
}
func (s *Service) read(req Request) (any, error) {
	if s.catalog == nil {
		return nil, ErrKernelUnavailable
	}
	if req.Read == nil || req.Guide != nil || len(req.Payload) > 0 {
		return nil, domain.ErrInvalidRequest
	}
	switch req.Read.ResourceType {
	case "catalog":
		entries := []CatalogEntry{}
		for _, skill := range s.catalog.Skills() {
			entries = append(entries, CatalogEntry{Name: skill.Name, Description: skill.Description, Status: skill.Metadata.Status, Version: skill.Metadata.Version, Roles: skill.Metadata.Roles, Scopes: skill.Metadata.Scopes})
		}
		return struct {
			Preview bool           `json:"preview"`
			Entries []CatalogEntry `json:"entries"`
		}{true, entries}, nil
	case "reference":
		if req.Read.Guide == nil || req.Read.BundleID == "" {
			return nil, domain.ErrInvalidRequest
		}
		bundle, err := s.catalog.Select(req.Read.Guide.Query(req.ProjectID))
		if err != nil {
			return nil, err
		}
		if bundle.ID != req.Read.BundleID {
			return nil, domain.ErrEvidenceUnavailable
		}
		data, err := bundle.ReadReference(req.Read.SkillID, req.Read.Path)
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(data) {
			return nil, domain.ErrUnsupported
		}
		return struct {
			BundleID string `json:"bundle_id"`
			Content  string `json:"content"`
			Preview  bool   `json:"preview"`
		}{bundle.ID, string(data), true}, nil
	default:
		return nil, ErrKernelUnavailable
	}
}
func ErrorResponse(commandID string, err error) Response {
	var remote *Fault
	if errors.As(err, &remote) {
		copy := *remote
		return Response{SchemaVersion: "v2", CommandID: commandID, Error: &copy}
	}

	fault := &Fault{Code: "internal_error", Message: "request failed"}
	switch {
	case errors.Is(err, ErrKernelUnavailable):
		fault = &Fault{Code: "kernel_unavailable", Message: "an active harness kernel is required"}
	case errors.Is(err, domain.ErrUnauthorized):
		fault = &Fault{Code: "unauthorized", Message: "caller is not authorized"}
	case errors.Is(err, domain.ErrInvalidRequest):
		fault = &Fault{Code: "invalid_request", Message: "request does not satisfy the schema"}
	case errors.Is(err, domain.ErrUnsupported):
		fault = &Fault{Code: "unsupported", Message: "requested capability or skill selection is unavailable"}
	case errors.Is(err, domain.ErrNotFound):
		fault = &Fault{Code: "not_found", Message: "requested resource was not found"}
	case errors.Is(err, domain.ErrEvidenceUnavailable):
		fault = &Fault{Code: "evidence_unavailable", Message: "requested fixed content is unavailable"}
	case errors.Is(err, domain.ErrBudgetExhausted):
		fault = &Fault{Code: "budget_exhausted", Message: "remaining execution budget is insufficient"}
	case errors.Is(err, domain.ErrSkillReviewRequired):
		fault = &Fault{Code: "skill_review_required", Message: "a confirmed skill defect must be resolved before source work resumes"}
	case errors.Is(err, domain.ErrConflict):
		fault = &Fault{Code: "conflict", Message: "current state conflicts with this request"}
	case errors.Is(err, skillset.ErrBundleBudget):
		fault = &Fault{Code: "bundle_budget_exceeded", Message: "required skill content exceeds the context budget"}
	}
	return Response{SchemaVersion: "v2", CommandID: commandID, Error: fault}
}
