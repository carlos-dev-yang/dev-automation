package contextassembly_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
	t.Helper()
	catalog, err := skillset.Load(context.Background(), skillset.FromFS(fstest.MapFS{"core/SKILL.md": {Data: []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nPreserve evidence and report uncertainty.\n")}}))
	if err != nil {
		t.Fatal(err)
	}
	store, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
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
	return contextassembly.Request{Contract: contract, Bundle: bundle, Role: "writer", Capability: domain.ExecutorCapability{Adapter: "local", Version: "1", Models: []string{"small"}, Efforts: []string{"low"}, ReportSchemas: []string{"worker-v2"}, FreshSession: true, ManagedMCP: true}, Input: input}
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
	if !strings.Contains(string(first.Prompt), "Preserve evidence") || !strings.Contains(string(first.Prompt), "preserve-meaning") || !strings.Contains(string(first.Prompt), first.Manifest.Contract.ID) {
		t.Fatal("required contract content lost")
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
