package contextassembly_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

func ref(data []byte) domain.ArtifactRef {
	sum := sha256.Sum256(data)
	h := hex.EncodeToString(sum[:])
	return domain.ArtifactRef{ID: "sha256:" + h, Hash: h, Size: int64(len(data))}
}
func assembly(t *testing.T) contextassembly.Request {
	request, _, _ := assemblyWithStore(t)
	return request
}
func assemblyWithStore(t *testing.T) (contextassembly.Request, *evidencefs.Store, string) {
	t.Helper()
	catalog, err := skillset.Load(context.Background(), skillset.FromFS(fstest.MapFS{"core/SKILL.md": {Data: []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nPreserve evidence and report uncertainty.\n")}}))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	store, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	snapshot, err := catalog.SaveSnapshot(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err = skillset.LoadSnapshot(context.Background(), store, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := catalog.Select(skillset.Query{Channel: "prod", RequiredIDs: []string{"core"}, ContextBudgetBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	input := []byte("작은 문서 수정. 외부에서 전달된 원문")
	contract := domain.ExecutionContract{SchemaVersion: "v2", RunID: "run", PlanRevision: 1, Workflow: "quick-document", WorkflowVersion: "v2.4", Grade: "lean", Input: ref(input), Sources: []domain.TrustSourceRef{{Kind: "settings", Scope: "p", Generation: 1, Snapshot: ref([]byte("settings"))}, {Kind: "skills", Scope: "global", Generation: 2, Snapshot: snapshot}}, Requirements: []string{"preserve-meaning"}, Checks: []domain.CheckSpec{}, Roles: []domain.RolePolicy{{Role: "writer", Mode: "work", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", BundleID: bundle.ID, RequiredSkills: []string{"core"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000, RequireMCP: true}}}
	profile := contract.Roles[0]
	profile.BundleID = ""
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "p", Workflows: []domain.WorkflowSettings{{Name: contract.Workflow, Version: contract.WorkflowVersion, Grade: contract.Grade, BudgetCalls: 2, Roles: []domain.RolePolicy{profile}, Steps: []domain.WorkflowStep{{Name: "write", Kind: domain.StepWork, Role: "writer", Requirements: contract.Requirements, Checks: []domain.CheckSpec{}, RequiredRoles: []string{}}}}}}
	raw, err := domain.EncodeStrict(settings)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := store.Stage(context.Background(), bytes.NewReader(raw), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	settingsRef, err := store.Finalize(context.Background(), staged)
	if err != nil {
		t.Fatal(err)
	}
	contract.Sources[0].Snapshot = settingsRef
	return contextassembly.Request{Contract: contract, Bundle: bundle, Role: "writer", Capability: domain.ExecutorCapability{Adapter: "local", Version: "1", Models: []string{"small"}, Efforts: []string{"low"}, ReportSchemas: []string{"worker-v2"}, FreshSession: true, ManagedMCP: true}, Input: input}, store, root
}
func TestInputFreezesContractSkillsAndRequestedSettingsWithoutInventingObservedModel(t *testing.T) {
	request := assembly(t)
	first, err := contextassembly.Assemble(request)
	if err != nil {
		t.Fatal(err)
	}
	again, err := contextassembly.Assemble(request)
	if err != nil {
		t.Fatal(err)
	}
	if first.Manifest.Prompt != again.Manifest.Prompt || first.Manifest.Contract != again.Manifest.Contract {
		t.Fatal("same contract produced unstable input")
	}
	if first.Manifest.Requested.Model != "small" || first.Manifest.EffectiveModel.Known || first.Manifest.EffectiveEffort.Known {
		t.Fatal("requested settings were reported as observed")
	}
	if strings.Contains(string(first.Prompt), "Preserve evidence") || first.Manifest.GuideBytes == 0 || !strings.Contains(string(first.Prompt), "rd_guide") || !strings.Contains(string(first.Prompt), "preserve-meaning") || !strings.Contains(string(first.Prompt), first.Manifest.Contract.ID) {
		t.Fatal("required contract content lost")
	}
	request.Contract.Roles[0].ContextBudgetBytes = len(first.Prompt) + 100
	if _, err := contextassembly.Assemble(request); !errors.Is(err, skillset.ErrBundleBudget) {
		t.Fatal("guide budget", err)
	}
	request = assembly(t)
	request.Contract.Roles[0].RequireMCP = false
	file, err := contextassembly.Assemble(request)
	if err != nil || !strings.Contains(string(file.Prompt), "Preserve evidence") || file.Manifest.GuideBytes != 0 {
		t.Fatal("file-only", err)
	}
	request.Input = []byte("silently substituted request")
	if _, err := contextassembly.Assemble(request); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatalf("input substitution accepted: %v", err)
	}
}
func TestInputRejectsUnsupportedEffortTamperedBundleAndBudgetTruncation(t *testing.T) {
	request := assembly(t)
	request.Capability.Efforts = []string{"high"}
	if _, err := contextassembly.Assemble(request); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatalf("silently discarded effort: %v", err)
	}
	request = assembly(t)
	request.Bundle.Must = "weakened skill"
	if _, err := contextassembly.Assemble(request); err == nil {
		t.Fatal("tampered bundle kept old identity")
	}
	request = assembly(t)
	request.Contract.Roles[0].ContextBudgetBytes = 32
	if _, err := contextassembly.Assemble(request); !errors.Is(err, skillset.ErrBundleBudget) {
		t.Fatalf("required input silently shortened: %v", err)
	}
}
func TestEvaluatorInputRequiresFixedTargetAndRejectsPrivateWorkerSummary(t *testing.T) {
	request := assembly(t)
	request.Role = "a"
	request.Contract.Roles[0].Role = "a"
	request.Contract.Roles[0].Mode = "evaluate"
	request.Contract.Roles[0].ReportSchema = "evaluation-v2"
	request.Capability.ReportSchemas = []string{"evaluation-v2"}
	if _, err := contextassembly.Assemble(request); err == nil {
		t.Fatal("evaluation without fixed target accepted")
	}
	request.Target = &domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref([]byte("answer")).ID, ContentHash: ref([]byte("answer")).Hash}}
	request.Summary = &contextassembly.Summary{Kind: "private_session", Ref: ref([]byte("private worker thoughts")), Text: []byte("private worker thoughts")}
	if _, err := contextassembly.Assemble(request); err == nil {
		t.Fatal("worker private session leaked to evaluation")
	}
	request.Summary = nil
	if _, err := contextassembly.Assemble(request); err != nil {
		t.Fatal(err)
	}
}

func TestPreparedManifestDoesNotAliasMutablePlanningSlices(t *testing.T) {
	request := assembly(t)
	prepared, err := contextassembly.Assemble(request)
	if err != nil {
		t.Fatal(err)
	}
	request.Contract.Roles[0].RequiredSkills[0] = "replacement"
	if prepared.Manifest.Requested.RequiredSkills[0] != "core" {
		t.Fatal("planning mutation changed prepared manifest")
	}
}

func TestContractCannotSubstituteAnotherApprovedSkillSource(t *testing.T) {
	request := assembly(t)
	request.Contract.Sources[1].Snapshot = ref([]byte("different approved source"))
	if _, err := contextassembly.Assemble(request); err == nil {
		t.Fatal("bundle source did not match frozen contract")
	}
}

func TestStoredExecutionInputReloadsExactlyAndMissingPromptBlocksExecution(t *testing.T) {
	request, store, root := assemblyWithStore(t)
	ctx := context.Background()
	saved, err := contextassembly.Persist(ctx, store, request)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := contextassembly.Load(ctx, store, saved, request.Capability)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := contextassembly.Assemble(request)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Prompt != expected.Manifest.Prompt || string(loaded.Prompt) != string(expected.Prompt) {
		t.Fatal("reloaded execution input drifted")
	}
	if err := os.Remove(filepath.Join(root, "objects", loaded.Manifest.Prompt.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := contextassembly.Load(ctx, store, saved, request.Capability); err == nil {
		t.Fatal("missing execution input replaced or accepted")
	}
}
