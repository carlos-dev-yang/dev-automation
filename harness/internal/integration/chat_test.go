package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
	"os"
	"path/filepath"
	"testing"
)

type chatFixture struct {
	root   string
	action string
	calls  int
	inputs [][]byte
}

func (f *chatFixture) Decide(_ context.Context, _ string, _ domain.Profile, input []byte) (domain.ChatDecision, domain.ExecutionUsage, error) {
	f.calls++
	f.inputs = append(f.inputs, input)
	d := domain.ChatDecision{Action: f.action, Message: "answer", Reason: "reason", Risk: "low", Size: "single"}
	if f.action == "read" {
		d.Tier = "READ.LIGHT"
	}
	if f.action == "error" {
		return d, domain.ExecutionUsage{}, domain.ErrEvidenceUnavailable
	}
	return d, domain.ExecutionUsage{}, nil
}
func chatService(t *testing.T, state *sqlite.Store, f *chatFixture) (*kernel.Service, *evidencefs.Store) {
	t.Helper()
	f.root = t.TempDir()
	fs, err := evidencefs.Open(f.root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fs.Close() })
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithTrustValidator(trust.New(fs)), kernel.WithChatHost(f), kernel.WithChatCapability(domain.ExecutorCapability{Version: "1", Models: []string{"small"}, Efforts: []string{"low"}}))
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "project", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2, Roles: []domain.RolePolicy{{Role: "reader", Mode: "inquiry", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"base"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}}, Steps: []domain.WorkflowStep{{Name: "answer", Kind: domain.StepWork, Role: "reader", RequiredRoles: []string{}, Checks: []domain.CheckSpec{}, Requirements: []string{"grounded-answer"}}}}}}
	settings.Chat = &domain.TierPolicy{Version: "one", Provider: "codex", CLI: "1", Tiers: domain.TierTable{domain.Light: {Model: "small", Effort: "low"}, "READ.LIGHT": {Model: "small", Effort: "low"}}}
	activate := func(n int64) error {
		raw, e := domain.EncodeStrict(settings)
		if e != nil {
			t.Fatal(e)
		}
		_, e = svc.ActivateTrustSource(t.Context(), "owner", domain.ActivationRequest{Scope: "project", Kind: "settings", Snapshot: evidence(t, fs, string(raw)), ExpectedGeneration: n, ApprovalRef: "review", Reason: "fixture"})
		return e
	}
	if err = activate(0); err != nil {
		t.Fatal(err)
	}
	settings.Chat.Tiers[domain.Light] = domain.Profile{Model: "invalid", Effort: "low"}
	if !errors.Is(activate(1), domain.ErrUnsupported) {
		t.Fatal("unsupported policy replaced active")
	}
	return svc, fs
}
func TestChatAuthorityAndOriginal(t *testing.T) {
	ctx := t.Context()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	host := &chatFixture{action: "question"}
	svc, fs := chatService(t, state, host)
	if _, err = svc.Chat(ctx, "other", "project", "api", "k", "", "first"); !errors.Is(err, domain.ErrUnauthorized) || host.calls != 0 {
		t.Fatal(err)
	}
	ask := func(key, parent, text string) domain.ChatResponse {
		t.Helper()
		v, e := svc.Chat(ctx, "owner", "project", "api", key, parent, text)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	a := ask("k", "", "first")
	if a.Status != "question" || ask("k", "", "first").ID != a.ID || host.calls != 1 {
		t.Fatal(a)
	}
	if _, err = svc.Chat(ctx, "owner", "project", "api", "k", "", "other"); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	host.action = "read"
	b := ask("k2", a.ID, "second ")
	if b.Ledger.HostCalls.Spent != 2 {
		t.Fatal("host budget")
	}
	if _, e := svc.Chat(ctx, "owner", "project", "api", "branch", a.ID, "stale"); !errors.Is(e, domain.ErrConflict) {
		t.Fatal(e)
	}
	if b.Status != "proposed" || len(b.Ledger.Calls) != 2 || b.Ledger.Missing != 2 {
		t.Fatal(b)
	}
	raw, err := fs.Read(ctx, b.Ledger.Calls[1].Prompt)
	if err != nil || string(raw) != string(host.inputs[1]) {
		t.Fatal("stdin lost", err)
	}
	r, err := svc.SubmitChat(ctx, "owner", "project", b.ID, true)
	if err != nil || r.Request.Text != "first\nsecond " || r.Request.Chat.Version != "one" {
		t.Fatal(r, err)
	}
	for _, action := range []string{"external", "error", "success"} {
		host.action = action
		v := ask(action, "", "전송")
		if _, e := svc.SubmitChat(ctx, "owner", "project", v.ID, true); e == nil || v.Status != "waiting" {
			t.Fatal(action, v)
		}
	}
	bindChannel(t, svc, channelScope())
	u := receptionUpdate()
	u.Envelope.Text = "any"
	u.Envelope.ReplyTo = ""
	host.action = "answer"
	receipt, err := svc.RecordChannelReception(ctx, "owner", u)
	if err != nil || receipt.RunID != "" || receipt.Reason != "chat" {
		t.Fatal(receipt, err)
	}
	reply, err := svc.ReadChannelReply(ctx, "owner", domain.ChannelReplyID(u.Envelope.MessageKey()))
	if err != nil || reply.Text != "AI · answer" {
		t.Fatal(reply, err)
	}
}

func TestChatLostInputStopsAdmission(t *testing.T) {
	ctx := t.Context()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	f := &chatFixture{action: "read"}
	svc, _ := chatService(t, state, f)
	v, err := svc.Chat(ctx, "owner", "project", "api", "query", "", "inspect")
	if err != nil || v.Status != "proposed" {
		t.Fatal(err, v)
	}
	ref := v.Ledger.Calls[0].Prompt
	if err = os.Remove(filepath.Join(f.root, "objects", ref.Hash)); err != nil {
		t.Fatal(err)
	}
	status, err := svc.ReadChat(ctx, "owner", "project", v.ID)
	if err != nil || status.Ledger.Calls[0].InputStatus != "missing_or_corrupt" {
		t.Fatal(status, err)
	}
	if _, err = svc.SubmitChat(ctx, "owner", "project", v.ID, true); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("lost stdin admitted", err)
	}
	if _, err = svc.Chat(ctx, "owner", "project", "api", "follow", v.ID, "more"); !errors.Is(err, domain.ErrEvidenceUnavailable) || f.calls != 1 {
		t.Fatal("lost ancestry forwarded", err)
	}
}
