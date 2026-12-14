package api

import (
	"context"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"strings"
	"unicode/utf8"
)

func WithManagedInputs(store ports.EvidenceStore) ManagedOption {
	return func(s *Service) { s.workerEvidence = store }
}

type ManagedGuideResult = contextassembly.ManagedGuideResult
type ManagedReference struct {
	Preview  bool   `json:"preview"`
	BundleID string `json:"bundle_id"`
	SkillID  string `json:"skill_id"`
	Path     string `json:"path"`
	Content  string `json:"content"`
}

func (s *Service) invokeWorker(ctx context.Context, command string, req Request, principal Principal) (any, error) {
	if principal.Actor != "" || principal.AttemptToken == "" {
		return nil, domain.ErrUnauthorized
	}
	if command == "report" {
		return s.reportFeedback(ctx, req, principal)
	}
	if command == "check" {
		return s.advisoryCheck(ctx, req, principal)
	}
	if command == "submit" {
		if req.Guide != nil || req.Read != nil {
			return nil, domain.ErrInvalidRequest
		}
		receipt, err := s.kernel.SubmitManagedReport(ctx, principal.AttemptToken, req.CommandID, req.ProjectID, req.Payload)
		if err == nil && s.wake != nil {
			s.wake()
		}
		return receipt, err
	}
	if command != "guide" && command != "read" {
		return nil, domain.ErrUnsupported
	}
	return s.readWorker(ctx, command, req, principal)
}

func (s *Service) readWorker(ctx context.Context, command string, req Request, principal Principal) (any, error) {
	if s.workerEvidence == nil {
		return nil, ErrKernelUnavailable
	}
	scope, err := s.kernel.ReadWorkerInput(ctx, principal.AttemptToken)
	if err != nil {
		return nil, err
	}
	if req.ProjectID != "" && req.ProjectID != scope.ProjectID {
		return nil, domain.ErrUnauthorized
	}
	// Selection and execution policy are fixed in this Attempt, not reselected from
	// request fields or the current active catalogue.
	if req.Guide != nil || len(req.Payload) > 0 {
		return nil, domain.ErrInvalidRequest
	}
	loaded, err := contextassembly.LoadStored(ctx, s.workerEvidence, scope.Input)
	if err != nil {
		return nil, err
	}
	if loaded.Manifest.Binding == nil || *loaded.Manifest.Binding != scope.Binding {
		return nil, domain.ErrConflict
	}
	bundle, err := skillset.LoadBundle(ctx, s.workerEvidence, loaded.Manifest.Bundle)
	if err != nil {
		return nil, err
	}
	m := loaded.Manifest
	d := domain.Delivery{Kind: command, Request: req.CommandID, Bundle: bundle.ID, Input: scope.Input.ID, Remaining: int64(m.Requested.ContextBudgetBytes) - m.Prompt.Size}
	var result any
	switch command {
	case "guide":
		if req.Read != nil {
			return nil, domain.ErrInvalidRequest
		}
		var schema []byte
		if m.Delivery == "mcp-v1" {
			schema, err = s.workerEvidence.Read(ctx, m.ReportSchema)
			if err != nil {
				return nil, err
			}
			if d.Request == "" {
				d.Request = "guide"
			}
		}
		for _, item := range bundle.Skills {
			d.Skills = append(d.Skills, domain.DeliveredSkill{ID: item.Name, Hash: item.BodyHash, Version: item.Version})
		}
		result = contextassembly.Guide(m, bundle, schema)
	case "read":
		result, err = s.selectRead(ctx, req.Read, scope, m, bundle, &d)
		if err != nil {
			return nil, err
		}
	default:
		return nil, domain.ErrUnsupported
	}
	// Artifact loading performs I/O; recheck revocation/lease before returning it.
	raw, err := json.Marshal(Response{SchemaVersion: "v2", CommandID: req.CommandID, Result: result})
	if err != nil {
		return nil, err
	}
	d.Bytes = int64(len(raw))
	d.Hash = domain.Digest(raw)
	d.Managed = m.Delivery == "mcp-v1"
	current, err := s.kernel.RecheckWorkerInput(ctx, principal.AttemptToken, &d)
	if err != nil {
		return nil, err
	}
	if current != scope {
		return nil, domain.ErrConflict
	}
	return result, nil
}
func (s *Service) selectRead(ctx context.Context, req *ReadRequest, scope kernel.WorkerInput, m domain.ExecutionInputManifest, bundle skillset.Bundle, d *domain.Delivery) (any, error) {
	if req == nil || req.FeedbackID != "" || req.RunID != "" || req.Guide != nil || req.BundleID != bundle.ID || req.SkillID == "" || req.Offset < 0 || req.Limit < 0 {
		return nil, domain.ErrInvalidRequest
	}
	d.Offset = req.Offset
	d.Limit = req.Limit
	d.Path = req.Path
	if req.ResourceType == "skill" {
		if m.Delivery != "mcp-v1" || req.Path != "" || req.Offset != 0 || req.Limit != 0 || strings.TrimSpace(req.Reason) == "" || len(req.Reason) > 512 {
			return nil, domain.ErrInvalidRequest
		}
		return s.optionalSkill(ctx, *req, scope, m, bundle, d)
	}
	if req.ResourceType != "reference" || req.Reason != "" {
		return nil, domain.ErrInvalidRequest
	}
	data, err := bundle.ReadReference(req.SkillID, req.Path)
	if err != nil {
		return nil, err
	}
	if req.Offset >= len(data) && req.Offset != 0 {
		return nil, domain.ErrInvalidRequest
	}
	data = data[req.Offset:]
	if req.Limit > 0 {
		data = data[:min(req.Limit, len(data))]
	}
	if !utf8.Valid(data) {
		return nil, domain.ErrUnsupported
	}
	d.Skills = []domain.DeliveredSkill{{ID: req.SkillID, Hash: domain.Digest(data)}}
	return ManagedReference{BundleID: bundle.ID, SkillID: req.SkillID, Path: req.Path, Content: string(data)}, nil
}

func (s *Service) optionalSkill(ctx context.Context, req ReadRequest, scope kernel.WorkerInput, m domain.ExecutionInputManifest, b skillset.Bundle, d *domain.Delivery) (any, error) {
	raw, err := s.workerEvidence.Read(ctx, m.Contract)
	if err != nil {
		return nil, err
	}
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(raw, &contract); err != nil {
		return nil, err
	}
	var source domain.ArtifactRef
	for _, ref := range contract.Sources {
		if ref.Kind == "skills" && ref.Snapshot.ID == b.SourceSnapshotID {
			source = ref.Snapshot
		}
	}
	catalog, err := skillset.LoadSnapshot(ctx, s.workerEvidence, source)
	if err != nil {
		return nil, err
	}
	query := skillset.WorkflowQuery(scope.ProjectID, domain.WorkflowStep{}, m.Requested)
	if m.Requested.Mode == "evaluate" && scope.ReviewerIndex > 0 {
		query.Stage = "stage-3-b"
	}
	query.RequiredIDs = []string{req.SkillID}
	selected, err := catalog.Select(query)
	if err != nil {
		return nil, err
	}
	item := selected.Skills[0]
	d.ReasonHash = domain.Digest([]byte(req.Reason))
	d.Skills = []domain.DeliveredSkill{{ID: item.Name, Version: item.Version, Hash: item.BodyHash}}
	return struct {
		Bundle  string                 `json:"bundle_id"`
		Skill   skillset.SelectedSkill `json:"skill"`
		Content string                 `json:"content"`
	}{b.ID, item, selected.Must}, nil
}
