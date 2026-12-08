package integration_test

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
)

func TestIntegrationPolicyKeepsHistoricalAuthorityAndSerializesReplacement(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "state.sqlite")
	state, err := sqlite.Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	registerProject(t, state, "owner", "p", "r")
	svc := testService(state, kernel.WithOperators([]string{"owner", "other"}), kernel.WithSyncRemoteInspector(&syncAdapter{}))
	remote := domain.SyncRemoteRegistration{ID: "origin", ProjectID: "p", Endpoint: "https://github.com/fixture/project.git", StableRef: "refs/heads/main"}
	if _, err := svc.RegisterSyncRemote(ctx, "owner", remote); err != nil {
		t.Fatal(err)
	}
	repository := domain.PRRepositoryRegistration{ProjectID: "p", RemoteID: "origin", Repository: domain.PRRepository{Provider: "github", Host: "github.com", ID: "42", Owner: "fixture", Name: "project"}}
	if _, err := svc.RegisterPRRepository(ctx, "owner", repository); err != nil {
		t.Fatal(err)
	}
	required := domain.TrustedCheck{Name: "harness/acceptance", AppID: 19}
	cmd := domain.IntegrationPolicyCommand{CommandID: "policy-1", ProjectID: "p", RemoteID: "origin", Reason: "configure desired baseline", Definition: domain.IntegrationPolicyDefinition{RequestedBaselineMode: "enforced", ApprovalPolicy: "owner_exact_candidate", MergeStrategy: "merge", AcceptanceCheck: &required, RequiredChecks: []domain.TrustedCheck{required}}}
	if _, err := svc.SetIntegrationPolicy(ctx, "other", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("foreign operator configured target", err)
	}
	if _, err := testService(state).SetIntegrationPolicy(ctx, "owner", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("owner without operator configured policy", err)
	}
	bad := cmd
	bad.RemoteID = "missing"
	if _, err := svc.SetIntegrationPolicy(ctx, "owner", bad); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	common := api.NewManaged(svc, nil, api.WithAdministration(fs, "/fixture/workspaces"))
	auth, err := protocol.OperatorAuth("owner", strings.Repeat("p", 32))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, strings.Repeat("p", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	adminRequest := api.AdminRequest{SchemaVersion: "v2", IntegrationPolicy: &cmd}
	if _, err := common.Admin(ctx, "set-integration-policy", adminRequest, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("worker changed policy", err)
	}
	mixed := adminRequest
	mixed.PRRepository = &repository
	if _, err := common.Admin(ctx, "set-integration-policy", mixed, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("mixed admin authority", err)
	}
	response, err := client.Admin(ctx, "set-integration-policy", adminRequest)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	var first domain.IntegrationPolicyRecord
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.DecodeStrict(raw, &first); err != nil {
		t.Fatal(err)
	}
	if first.Revision != 1 || first.Hash == "" || first.Repository.Registration != repository || first.WorkBranchPattern != "refs/heads/codex/{run_id}" {
		t.Fatal(first, err)
	}
	if replay, err := svc.SetIntegrationPolicy(ctx, "owner", cmd); err != nil || !reflect.DeepEqual(first, replay) {
		t.Fatal(replay, err)
	}
	changed := cmd
	changed.Reason = "different approval"
	if _, err := svc.SetIntegrationPolicy(ctx, "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("command overwritten", err)
	}
	// Two independent callers approving replacement of revision 1 cannot both win.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, id := range []string{"revision-a", "revision-b"} {
		next := cmd
		next.CommandID = id
		next.ExpectedRevision = 1
		next.Definition.RequestedBaselineMode = "manual"
		wg.Go(func() { _, err := svc.SetIntegrationPolicy(ctx, "owner", next); results <- err })
	}
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, domain.ErrConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatal(successes, conflicts)
	}
	latest, err := svc.ReadIntegrationPolicy(ctx, "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
	if err != nil || latest.Revision != 2 || latest.Hash == first.Hash || latest.Command.Definition.RequestedBaselineMode != "manual" {
		t.Fatal(latest, err)
	}
	if replay, err := svc.SetIntegrationPolicy(ctx, "owner", cmd); err != nil || !reflect.DeepEqual(replay, first) {
		t.Fatal("replay replaced current policy", replay, err)
	}
	again, err := svc.ReadIntegrationPolicy(ctx, "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"})
	if err != nil || !reflect.DeepEqual(again, latest) {
		t.Fatal("old receipt reactivated policy", again, err)
	}
	if _, err := svc.ReadIntegrationPolicy(ctx, "other", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	query := domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin", Revision: 1}
	response, err = client.Admin(ctx, "read-integration-policy", api.AdminRequest{SchemaVersion: "v2", IntegrationPolicyQuery: &query})
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err = domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var throughHTTP domain.IntegrationPolicyRecord
	if err := domain.DecodeStrict(raw, &throughHTTP); err != nil || !reflect.DeepEqual(throughHTTP, first) {
		t.Fatal(throughHTTP, err)
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = sqlite.Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	svc = testService(state)
	historical, err := svc.ReadIntegrationPolicy(ctx, "owner", domain.IntegrationPolicyQuery{ProjectID: "p", RemoteID: "origin", Revision: 1})
	if err != nil || !reflect.DeepEqual(first, historical) {
		t.Fatal("restart lost policy provenance", historical, err)
	}
}

func TestIntegrationPolicyDistinguishesRequestedProtectionFromTrustedCheckSource(t *testing.T) {
	// A manual baseline can remain lightweight; requesting enforcement requires
	// explicit App provenance but is still configuration, never server evidence.
	definition := domain.IntegrationPolicyDefinition{RequestedBaselineMode: "manual", ApprovalPolicy: "owner_exact_candidate", MergeStrategy: "squash"}
	if err := definition.Validate(); err != nil {
		t.Fatal(err)
	}
	definition.RequestedBaselineMode = "enforced"
	if err := definition.Validate(); err == nil {
		t.Fatal("enforced request omitted acceptance source")
	}
	trusted := domain.TrustedCheck{Name: "harness/acceptance", AppID: 19}
	definition.AcceptanceCheck = &trusted
	definition.RequiredChecks = []domain.TrustedCheck{trusted}
	if err := definition.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"any_app", "missing_required_acceptance", "duplicate_name", "unknown_mode", "approval_bypass"} {
		t.Run(scenario, func(t *testing.T) {
			d := definition
			check := trusted
			d.AcceptanceCheck = &check
			d.RequiredChecks = append([]domain.TrustedCheck(nil), definition.RequiredChecks...)
			switch scenario {
			case "any_app":
				check.AppID = -1
				d.RequiredChecks[0].AppID = -1
			case "missing_required_acceptance":
				d.RequiredChecks = nil
			case "duplicate_name":
				d.RequiredChecks = append(d.RequiredChecks, domain.TrustedCheck{Name: trusted.Name, AppID: 20})
			case "unknown_mode":
				d.RequestedBaselineMode = "automatically-protected"
			case "approval_bypass":
				d.ApprovalPolicy = "worker_claim"
			}
			if err := d.Validate(); err == nil {
				t.Fatal("ambiguous or bypassed source accepted", d)
			}
		})
	}
}
