package integration_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
)

func TestAdminImportsImmutableSkillsButOnlyExplicitApprovalActivates(t *testing.T) {
	ctx := context.Background()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	evidence, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer evidence.Close()
	svc := kernel.New(state, kernel.WithEvidence(evidence), kernel.WithOperators([]string{"owner"}), kernel.WithTrustValidator(trust.New(evidence)))
	service := api.NewManaged(svc, nil, api.WithAdministration(evidence, t.TempDir()))
	token := strings.Repeat("x", 40)
	auth, _ := protocol.OperatorAuth("owner", token)
	handler, _ := protocol.NewHandler(service, auth)
	server := httptest.NewServer(handler)
	defer server.Close()
	client, _ := protocol.NewClient(server.URL, token)
	defer client.Close()
	request := api.AdminRequest{SchemaVersion: "v2", Skills: []skillset.PackageFile{{Skill: "base", Path: "SKILL.md", Data: []byte("---\nname: base\ndescription: base\nmetadata:\n  status: official\n  version: '1.0'\n  scopes: [core]\n---\nPinned rule")}}}
	response, err := client.Admin(ctx, "import-skills", request)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	ref := domain.ArtifactRef{}
	raw, err := domain.EncodeStrict(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	if err := domain.DecodeStrict(raw, &ref); err != nil {
		t.Fatal(err)
	}
	if _, err := state.ReadActivation(ctx, "skills", "global"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("import activated policy", err)
	}
	if _, err := service.Admin(ctx, "import-skills", request, api.Principal{Actor: "intruder"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("unauthorized import", err)
	}
	activation := api.AdminRequest{SchemaVersion: "v2", Activation: &domain.ActivationRequest{Kind: "skills", Scope: "global", Snapshot: ref, ApprovalRef: "explicit-human-approval", Reason: "initial policy"}}
	if _, err := service.Admin(ctx, "activate", activation, api.Principal{Actor: "owner", AttemptToken: "worker"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("worker activated", err)
	}
	response, err = client.Admin(ctx, "activate", activation)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	request.Skills[0].Data = []byte("bad skill")
	response, err = client.Admin(ctx, "import-skills", request)
	if err != nil || response.Error == nil {
		t.Fatal("invalid skill imported", response, err)
	}
	response, err = client.Admin(ctx, "activate", activation)
	if err != nil || response.Error == nil || response.Error.Code != "conflict" {
		t.Fatal("stale activation accepted", response, err)
	}
	current, err := state.ReadActivation(ctx, "skills", "global")
	if err != nil || current.Generation != 1 || current.Snapshot != ref {
		t.Fatal("failed operation changed active snapshot", current, err)
	}
}
