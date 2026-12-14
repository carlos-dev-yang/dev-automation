package contextassembly

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"slices"
	"text/template"
	"unicode/utf8"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

//go:embed input.tmpl
var inputTemplate string

const assemblerVersion = "context-v6"

type Summary struct {
	Kind string
	Ref  domain.ArtifactRef
	Text []byte
}
type Request struct {
	TargetBody      *domain.ArtifactRef
	PlanningContext *domain.PlanningContext
	Progress        *domain.Candidate
	Binding         *domain.ExecutionBinding
	Contract        domain.ExecutionContract
	Bundle          skillset.Bundle
	Role            string
	Capability      domain.ExecutorCapability
	Input           []byte
	Summary         *Summary
	Target          *domain.Target
}
type PreparedInput struct {
	Manifest         domain.ExecutionInputManifest
	Contract, Prompt []byte
}

func contentRef(data []byte) domain.ArtifactRef {
	sum := sha256.Sum256(data)
	h := hex.EncodeToString(sum[:])
	return domain.ArtifactRef{ID: "sha256:" + h, Hash: h, Size: int64(len(data))}
}
func verifyText(ref domain.ArtifactRef, data []byte) error {
	if !ref.Valid() || contentRef(data) != ref || !utf8.Valid(data) {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
func policyFor(r Request) (domain.RolePolicy, error) {
	for _, policy := range r.Contract.Roles {
		if policy.Role == r.Role {
			return policy, nil
		}
	}
	return domain.RolePolicy{}, domain.ErrUnauthorized
}
func checkCapability(policy domain.RolePolicy, cap domain.ExecutorCapability) error {
	if cap.Adapter != policy.Adapter || cap.Version == "" || !slices.Contains(cap.Models, policy.Model) || !slices.Contains(cap.Efforts, policy.Effort) || !slices.Contains(cap.ReportSchemas, policy.ReportSchema) || !cap.FreshSession || (policy.RequireMCP && !cap.ManagedMCP) {
		return domain.ErrUnsupported
	}
	return nil
}
func validateRequest(r Request) (domain.RolePolicy, error) {
	if err := r.Contract.Validate(); err != nil {
		return domain.RolePolicy{}, err
	}
	if r.Binding != nil && !r.Binding.ValidFor(r.Contract, r.Role) {
		return domain.RolePolicy{}, domain.ErrConflict
	}
	p, err := policyFor(r)
	if err != nil {
		return p, err
	}
	if err := checkCapability(p, r.Capability); err != nil {
		return p, err
	}
	if err := verifyText(r.Contract.Input, r.Input); err != nil {
		return p, err
	}
	if err := r.Bundle.Verify(); err != nil {
		return p, err
	}
	for _, source := range r.Contract.Sources {
		if source.Kind == "skills" && r.Bundle.SourceSnapshotID != source.Snapshot.ID {
			return p, domain.ErrEvidenceUnavailable
		}
	}
	if r.Bundle.ID != p.BundleID {
		return p, domain.ErrEvidenceUnavailable
	}
	for _, id := range p.RequiredSkills {
		if !slices.ContainsFunc(r.Bundle.Skills, func(s skillset.SelectedSkill) bool { return s.Name == id }) {
			return p, domain.ErrEvidenceUnavailable
		}
	}
	if (p.Mode == "evaluate" && r.Target == nil) || (r.Target != nil && !r.Target.Valid()) {
		return p, domain.ErrInvalidRequest
	}
	if err := validateInputReferences(r, p); err != nil {
		return p, err
	}
	if r.Summary != nil {
		if !slices.Contains([]string{"progress", "decision", "failure", "acceptance"}, r.Summary.Kind) || (p.Mode == "evaluate" && r.Summary.Kind != "acceptance") {
			return p, domain.ErrUnauthorized
		}
		if err := verifyText(r.Summary.Ref, r.Summary.Text); err != nil {
			return p, err
		}
	}
	return p, nil
}

type templateData struct {
	SourceJSON                                                                                                                       string
	Mode                                                                                                                             string
	PathsJSON                                                                                                                        string
	BindingJSON                                                                                                                      string
	ReportSchemaJSON                                                                                                                 string
	Assembler, ContractID, PolicyJSON, TargetJSON, RequirementsJSON, ChecksJSON, BundleID, Must, InputJSON, SummaryKind, SummaryJSON string
}

func jsonText(value any) (string, error) { raw, err := json.Marshal(value); return string(raw), err }
func Assemble(r Request) (PreparedInput, error) {
	var result PreparedInput
	policy, err := validateRequest(r)
	if err != nil {
		return result, err
	}
	schema, err := domain.ReportSchema(policy.ReportSchema)
	if err != nil {
		return result, err
	}
	contract, err := domain.EncodeStrict(r.Contract)
	if err != nil {
		return result, err
	}
	manifest := domain.ExecutionInputManifest{TargetBody: r.TargetBody, PlanningContext: r.PlanningContext, Progress: r.Progress, Source: r.Contract.Source.Clone(), SchemaVersion: "v2", AssemblerVersion: assemblerVersion, Template: contentRef([]byte(inputTemplate)), Contract: contentRef(contract), UserInput: r.Contract.Input, BundleID: r.Bundle.ID, Target: r.Target, Requested: policy, AdapterVersion: r.Capability.Version}
	if r.Binding != nil {
		binding := *r.Binding
		manifest.Binding = &binding
	}
	manifest.ReportSchema = contentRef(schema)
	manifest.Requested.RequiredSkills = slices.Clone(policy.RequiredSkills)
	if r.Target != nil {
		target := *r.Target
		if target.Commit != nil {
			commit := *target.Commit
			target.Commit = &commit
		}
		if target.Artifact != nil {
			artifact := *target.Artifact
			target.Artifact = &artifact
		}
		manifest.Target = &target
	}
	data, err := renderData(r, manifest)
	if err != nil {
		return result, err
	}
	data.ReportSchemaJSON = string(schema)
	source := inputTemplate
	if r.Bundle.SelectionVersion == "explicit-v2" {
		manifest.Delivery = "file-v1"
		if policy.RequireMCP {
			manifest.Delivery = "mcp-v1"
			source = managedTemplate
			manifest.Template = contentRef([]byte(source))
			data.Must = ""
			guide := Guide(manifest, r.Bundle, schema)
			raw, err := json.Marshal(guide)
			if err != nil {
				return result, err
			}
			manifest.GuideBytes = len(raw) + len(guideEnvelope)
		}
	}
	parsed, err := template.New("execution-input").Option("missingkey=error").Parse(source)
	if err != nil {
		return result, err
	}
	var rendered bytes.Buffer
	if err := parsed.Execute(&rendered, data); err != nil {
		return result, err
	}
	if rendered.Len()+manifest.GuideBytes > policy.ContextBudgetBytes {
		return result, skillset.ErrBundleBudget
	}
	if r.Summary != nil {
		summary := r.Summary.Ref
		manifest.Summary = &summary
		manifest.SummaryKind = r.Summary.Kind
	}
	manifest.Prompt = contentRef(rendered.Bytes())
	result = PreparedInput{Manifest: manifest, Contract: contract, Prompt: rendered.Bytes()}
	return result, nil
}
func renderData(r Request, m domain.ExecutionInputManifest) (templateData, error) {
	data := templateData{Mode: m.Requested.Mode, Assembler: assemblerVersion, ContractID: m.Contract.ID, BundleID: r.Bundle.ID, Must: r.Bundle.Must, SummaryKind: "none", SummaryJSON: "null"}
	var err error
	data.SourceJSON, err = jsonText(r.Contract.Source)
	if err != nil {
		return data, err
	}
	data.PathsJSON, err = jsonText(r.Contract.DeclaredPaths)
	if err != nil {
		return data, err
	}
	data.BindingJSON, err = jsonText(r.Binding)
	if err != nil {
		return data, err
	}
	data.PolicyJSON, err = jsonText(m.Requested)
	if err != nil {
		return data, err
	}
	data.TargetJSON, err = jsonText(r.Target)
	if err != nil {
		return data, err
	}
	data.RequirementsJSON, err = jsonText(r.Contract.Requirements)
	if err != nil {
		return data, err
	}
	data.ChecksJSON, err = jsonText(r.Contract.Checks)
	if err != nil {
		return data, err
	}
	data.InputJSON, err = jsonText(string(r.Input))
	if err != nil {
		return data, err
	}
	if r.Summary != nil {
		data.SummaryKind = r.Summary.Kind
		data.SummaryJSON, err = jsonText(string(r.Summary.Text))
	}
	return data, err
}

func validProgress(p *domain.Candidate, binding *domain.ExecutionBinding) bool {
	if p == nil {
		return true
	}
	return binding != nil && p.StepID != "" && p.StepID != binding.StepID && p.AttemptID != "" && p.PlanRevision == binding.PlanRevision && p.Generation > 0 && p.Target.Valid() && p.Target.Kind == domain.TargetCommit && p.Manifest.Valid() && p.Report.Valid()
}

func validateInputReferences(r Request, p domain.RolePolicy) error {
	if r.TargetBody != nil && (!r.TargetBody.Valid() || r.Target == nil || r.Target.Kind != domain.TargetArtifact || r.Target.Artifact.ID != r.TargetBody.ID || r.Target.Artifact.ContentHash != r.TargetBody.Hash) {
		return domain.ErrConflict
	}
	if r.PlanningContext != nil && ((p.Mode != "plan" && p.Mode != "evaluate") || !r.PlanningContext.ValidFor(r.Binding)) {
		return domain.ErrConflict
	}
	if !validProgress(r.Progress, r.Binding) {
		return domain.ErrConflict
	}

	return nil
}

//go:embed managed.tmpl
var managedTemplate string

const guideEnvelope = `{"schema_version":"v2","command_id":"guide","result":}`

type ManagedGuideResult struct {
	ReportSchema json.RawMessage         `json:"report_schema,omitempty"`
	Preview      bool                    `json:"preview"`
	Binding      domain.ExecutionBinding `json:"binding"`
	Contract     domain.ArtifactRef      `json:"contract"`
	Bundle       skillset.Bundle         `json:"bundle"`
}

func Guide(m domain.ExecutionInputManifest, b skillset.Bundle, schema []byte) ManagedGuideResult {
	g := ManagedGuideResult{Contract: m.Contract, Bundle: b, ReportSchema: schema}
	if m.Binding != nil {
		g.Binding = *m.Binding
	}
	return g
}
