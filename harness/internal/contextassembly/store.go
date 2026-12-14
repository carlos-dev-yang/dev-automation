package contextassembly

import (
	"bytes"
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
)

func persistBytes(ctx context.Context, store ports.EvidenceStore, raw []byte) (domain.ArtifactRef, error) {
	stage, err := store.Stage(ctx, bytes.NewReader(raw), 4<<20)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return store.Finalize(ctx, stage)
}
func verifySources(ctx context.Context, store ports.EvidenceStore, contract domain.ExecutionContract) error {
	for _, ref := range append(contract.Recovery.EvidenceRefs(), contract.PlanningRetry.EvidenceRefs()...) {
		if err := store.Verify(ctx, ref); err != nil {
			return err
		}
	}
	if d := contract.Development; d != nil {
		if err := store.Verify(ctx, d.PlanningSnapshot); err != nil {
			return err
		}
		for _, public := range []*domain.PlanningContext{&d.Frame, &d.Blueprint} {
			if err := verifyPlanningContext(ctx, store, public); err != nil {
				return err
			}
		}
	}
	validator := trust.New(store)
	for _, source := range contract.Sources {
		if err := validator.Validate(ctx, source.Kind, source.Scope, source.Snapshot); err != nil {
			return err
		}
	}
	return nil
}
func Persist(ctx context.Context, store ports.EvidenceStore, request Request) (domain.ArtifactRef, error) {
	if request.TargetBody != nil {
		if err := store.Verify(ctx, *request.TargetBody); err != nil {
			return domain.ArtifactRef{}, err
		}
	}
	if err := verifyProgress(ctx, store, request.Progress); err != nil {
		return domain.ArtifactRef{}, err
	}
	if err := verifyPlanningContext(ctx, store, request.PlanningContext); err != nil {
		return domain.ArtifactRef{}, err
	}
	prepared, err := Assemble(request)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	if err := verifySources(ctx, store, request.Contract); err != nil {
		return domain.ArtifactRef{}, err
	}
	var source domain.ArtifactRef
	for _, item := range request.Contract.Sources {
		if item.Kind == "skills" {
			source = item.Snapshot
		}
	}
	bundle, err := skillset.SaveBundle(ctx, store, source, request.Bundle)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	prepared.Manifest.Bundle = bundle
	schema, err := domain.ReportSchema(prepared.Manifest.Requested.ReportSchema)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	templateSource := inputTemplate
	if prepared.Manifest.Delivery == "mcp-v1" {
		templateSource = managedTemplate
	}
	entries := [][]byte{request.Input, prepared.Contract, prepared.Prompt, []byte(templateSource), schema}
	if request.Summary != nil {
		entries = append(entries, request.Summary.Text)
	}
	for _, entry := range entries {
		if _, err := persistBytes(ctx, store, entry); err != nil {
			return domain.ArtifactRef{}, err
		}
	}
	raw, err := domain.EncodeStrict(prepared.Manifest)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return persistBytes(ctx, store, raw)
}

// Load reconstructs the exact approved input and checks current adapter capabilities.
// Missing/corrupt objects or an unsupported assembler/template require explicit replan.
func Load(ctx context.Context, store ports.EvidenceStore, ref domain.ArtifactRef, capability domain.ExecutorCapability) (PreparedInput, error) {
	var empty PreparedInput
	raw, err := store.Read(ctx, ref)
	if err != nil {
		return empty, err
	}
	var manifest domain.ExecutionInputManifest
	if err := domain.DecodeStrict(raw, &manifest); err != nil {
		return empty, err
	}
	request, err := loadRequest(ctx, store, manifest, capability)
	if err != nil {
		return empty, err
	}
	prepared, err := Assemble(request)
	if err != nil {
		return empty, err
	}
	prepared.Manifest.Bundle = manifest.Bundle
	observed, err := domain.EncodeStrict(manifest)
	if err != nil {
		return empty, err
	}
	expected, err := domain.EncodeStrict(prepared.Manifest)
	if err != nil {
		return empty, err
	}
	if !bytes.Equal(observed, expected) {
		return empty, domain.ErrEvidenceUnavailable
	}
	for _, artifact := range []domain.ArtifactRef{manifest.Template, manifest.ReportSchema, manifest.Prompt} {
		if err := store.Verify(ctx, artifact); err != nil {
			return empty, err
		}
	}
	return prepared, nil
}
func loadRequest(ctx context.Context, store ports.EvidenceStore, m domain.ExecutionInputManifest, cap domain.ExecutorCapability) (Request, error) {
	request := Request{TargetBody: m.TargetBody, PlanningContext: m.PlanningContext, Progress: m.Progress, Binding: m.Binding, Role: m.Requested.Role, Capability: cap, Target: m.Target}
	if m.TargetBody != nil {
		if err := store.Verify(ctx, *m.TargetBody); err != nil {
			return request, err
		}
	}
	if err := verifyProgress(ctx, store, m.Progress); err != nil {
		return request, err
	}
	if err := verifyPlanningContext(ctx, store, m.PlanningContext); err != nil {
		return request, err
	}
	if m.SchemaVersion != "v2" || m.AssemblerVersion != assemblerVersion || m.AdapterVersion != cap.Version {
		return request, domain.ErrUnsupported
	}
	raw, err := store.Read(ctx, m.Contract)
	if err != nil {
		return request, err
	}
	if err := domain.DecodeStrict(raw, &request.Contract); err != nil {
		return request, err
	}
	if err := request.Contract.Validate(); err != nil {
		return request, err
	}
	if err := verifySources(ctx, store, request.Contract); err != nil {
		return request, err
	}
	request.Bundle, err = skillset.LoadBundle(ctx, store, m.Bundle)
	if err != nil {
		return request, err
	}
	request.Input, err = store.Read(ctx, m.UserInput)
	if err != nil {
		return request, err
	}
	if m.Summary != nil {
		summary, err := store.Read(ctx, *m.Summary)
		if err != nil {
			return request, err
		}
		request.Summary = &Summary{Kind: m.SummaryKind, Ref: *m.Summary, Text: summary}
	}
	return request, nil
}

// LoadStored restores and verifies historical content using its recorded adapter contract.
// It does not claim that the current host can execute that contract.
func LoadStored(ctx context.Context, store ports.EvidenceStore, ref domain.ArtifactRef) (PreparedInput, error) {
	raw, err := store.Read(ctx, ref)
	if err != nil {
		return PreparedInput{}, err
	}
	var m domain.ExecutionInputManifest
	if err := domain.DecodeStrict(raw, &m); err != nil {
		return PreparedInput{}, err
	}
	p := m.Requested
	historical := domain.ExecutorCapability{Adapter: p.Adapter, Version: m.AdapterVersion, Models: []string{p.Model}, Efforts: []string{p.Effort}, ReportSchemas: []string{p.ReportSchema}, FreshSession: true, ManagedMCP: p.RequireMCP}
	return Load(ctx, store, ref, historical)
}

func VerifyStored(ctx context.Context, store ports.EvidenceStore, ref domain.ArtifactRef) error {
	_, err := LoadStored(ctx, store, ref)
	return err
}

// Check public accepted evidence only; no evaluator-private context is copied.
func verifyProgress(ctx context.Context, store ports.EvidenceStore, progress *domain.Candidate) error {
	if progress == nil {
		return nil
	}
	for _, ref := range []domain.ArtifactRef{progress.Manifest, progress.Report} {
		if err := store.Verify(ctx, ref); err != nil {
			return err
		}
	}
	return nil
}

func verifyPlanningContext(ctx context.Context, store ports.EvidenceStore, p *domain.PlanningContext) error {
	if p == nil {
		return nil
	}
	for _, ref := range []domain.ArtifactRef{p.Body, p.Candidate.Manifest, p.Candidate.Report} {
		if err := store.Verify(ctx, ref); err != nil {
			return err
		}
	}
	return nil
}
