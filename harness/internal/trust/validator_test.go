package trust_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
)

func TestSettingsCannotExpandRuntimeAuthorityOrChangeActivationScope(t *testing.T) {
	ctx := context.Background()
	store, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	save := func(raw []byte) domain.ArtifactRef {
		t.Helper()
		stage, err := store.Stage(ctx, bytes.NewReader(raw), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := store.Finalize(ctx, stage)
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "project", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2, Roles: []domain.RolePolicy{{Role: "reader", Mode: "inquiry", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"base"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}}, Steps: []domain.WorkflowStep{{Name: "answer", Kind: domain.StepWork, Role: "reader", RequiredRoles: []string{}, Checks: []domain.CheckSpec{}, Requirements: []string{"grounded-answer"}}}}}}
	raw, err := domain.EncodeStrict(settings)
	if err != nil {
		t.Fatal(err)
	}
	validator := trust.New(store)
	ref := save(raw)
	if err := validator.Validate(ctx, "settings", "project", ref); err != nil {
		t.Fatal(err)
	}
	if err := validator.Validate(ctx, "settings", "global", ref); err == nil {
		t.Fatal("project snapshot activated globally")
	}
	altered := strings.Replace(string(raw), `"scope":"project"`, `"scope":"project","executable":"/bin/unsafe"`, 1)
	if err := validator.Validate(ctx, "settings", "project", save([]byte(altered))); err == nil {
		t.Fatal("settings gained executable authority")
	}
}
