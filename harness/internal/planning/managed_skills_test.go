package planning_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func TestManagedGuideUsesCurrentAttemptSnapshotAndRevokesAccess(t *testing.T) {
	compiler, evidence, run, _, _ := fixtureWithTimeout(t, 10000)
	ctx := context.Background()
	catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{
		"core/SKILL.md":           {Data: []byte("---\nname: core\ndescription: core\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nFixed mandatory instruction.")},
		"core/references/note.md": {Data: []byte("fixed reference")},
	}))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := catalog.SaveSnapshot(ctx, evidence)
	if err != nil {
		t.Fatal(err)
	}
	run.TrustSources[1].Snapshot = snapshot
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, run) }); err != nil {
		t.Fatal(err)
	}
	service := kernel.New(state, kernel.WithExecutionInputs(compiler), kernel.WithEvidence(evidence))
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetPlan(ctx, run.ID, "owner", run.Version, plan); err != nil {
		t.Fatal(err)
	}
	ready, _ := state.FindActionCandidates(ctx, 10)
	allocated, err := service.Claim(ctx, ready[0])
	if err != nil {
		t.Fatal(err)
	}
	common := api.NewManaged(service, nil, api.WithManagedInputs(evidence))
	request := api.Request{SchemaVersion: "v2", ProjectID: "p"}
	if _, err := common.Invoke(ctx, "guide", request, api.Principal{AttemptToken: allocated.Token}); err == nil {
		t.Fatal("unstarted allocation borrowed guide")
	}
	effects, _ := state.PendingEffects(ctx, 10)
	start, err := service.BeginStart(ctx, effects[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	principal := api.Principal{AttemptToken: start.Token}
	value, err := common.Invoke(ctx, "guide", request, principal)
	if err != nil {
		t.Fatal(err)
	}
	guide := value.(api.ManagedGuideResult)
	if guide.Preview || guide.Binding.RunID != run.ID || guide.Binding.PlanHash != plan.ContractHash || !strings.Contains(guide.Bundle.Must, "Fixed mandatory instruction") || guide.Bundle.SourceSnapshotID != snapshot.ID {
		t.Fatal(guide)
	}
	operator, err := protocol.OperatorAuth("owner", strings.Repeat("o", 32))
	if err != nil {
		t.Fatal(err)
	}
	auth, err := protocol.WorkerAuth(operator, func(ctx context.Context, token string) error {
		_, err := service.ReadWorkerInput(ctx, token)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, start.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	response, err := client.Invoke(ctx, "guide", request)
	if err != nil || response.Error != nil {
		t.Fatal("managed HTTP guide", response, err)
	}
	if response, err := client.Control(ctx, "cancel", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID}); err != nil || response.Error == nil {
		t.Fatal("worker acquired user control", response, err)
	}
	read := api.Request{SchemaVersion: "v2", ProjectID: "p", Read: &api.ReadRequest{ResourceType: "reference", BundleID: guide.Bundle.ID, SkillID: "core", Path: "references/note.md"}}
	value, err = common.Invoke(ctx, "read", read, principal)
	if err != nil || value.(api.ManagedReference).Content != "fixed reference" {
		t.Fatal(value, err)
	}
	for _, bad := range []api.Request{
		{SchemaVersion: "v2", ProjectID: "other"},
		{SchemaVersion: "v2", Guide: &api.GuideRequest{Role: "administrator"}},
	} {
		if _, err := common.Invoke(ctx, "guide", bad, principal); err == nil {
			t.Fatal("caller changed authority", bad)
		}
	}
	read.Read.Path = "../SKILL.md"
	if _, err := common.Invoke(ctx, "read", read, principal); err == nil {
		t.Fatal("reference escaped bundle")
	}
	read.Read.Path = "references/note.md"
	read.Read.BundleID = "foreign-bundle"
	if _, err := common.Invoke(ctx, "read", read, principal); err == nil {
		t.Fatal("foreign bundle accepted")
	}
	revoking := &revokeOnRead{EvidenceStore: evidence, revoke: func() {
		if err := service.Cancel(ctx, run.ID, "owner"); err != nil {
			t.Fatal(err)
		}
	}}
	raceAPI := api.NewManaged(service, nil, api.WithManagedInputs(revoking))
	if _, err := raceAPI.Invoke(ctx, "guide", request, principal); err == nil {
		t.Fatal("in-flight revocation ignored")
	}
	if err := service.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := common.Invoke(ctx, "guide", request, principal); err == nil {
		t.Fatal("cancelled token still reads")
	}
	response, err = client.Invoke(ctx, "guide", request)
	if err != nil || response.Error == nil {
		t.Fatal("revoked HTTP token", response, err)
	}
}

type revokeOnRead struct {
	ports.EvidenceStore
	once   sync.Once
	revoke func()
}

func (s *revokeOnRead) Read(ctx context.Context, ref domain.ArtifactRef) ([]byte, error) {
	s.once.Do(s.revoke)
	return s.EvidenceStore.Read(ctx, ref)
}
