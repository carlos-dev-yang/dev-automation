package integration_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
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
	if f.action == "work" {
		d.Tier = "WORK.LIGHT"
		d.Review = "REVIEW.LIGHT"
	}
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
	svc := testService(state, kernel.WithEvidence(fs), kernel.WithOperators([]string{"owner"}), kernel.WithTrustValidator(trust.New(fs)), kernel.WithChatHost(f), kernel.WithProjectInspector(f), kernel.WithChatCapability(domain.ExecutorCapability{Version: "1", Models: []string{"small"}, Efforts: []string{"low"}}))
	settings := domain.SettingsSnapshot{SchemaVersion: "v2", Kind: "settings", Scope: "project", Workflows: []domain.WorkflowSettings{{Name: "inquiry", Version: "v2.4", Grade: "lean", BudgetCalls: 2, Roles: []domain.RolePolicy{{Role: "reader", Mode: "inquiry", Adapter: "local", Model: "small", Effort: "low", SessionPolicy: "fresh", ReportSchema: "worker-v2", RequiredSkills: []string{"base"}, ContextBudgetBytes: 16384, TimeoutMillis: 1000}}, Steps: []domain.WorkflowStep{{Name: "answer", Kind: domain.StepWork, Role: "reader", RequiredRoles: []string{}, Checks: []domain.CheckSpec{}, Requirements: []string{"grounded-answer"}}}}}}
	settings.Chat = &domain.TierPolicy{Version: "one", Provider: "codex", CLI: "1", Tiers: domain.TierTable{domain.Light: {Model: "small", Effort: "low"}, "READ.LIGHT": {Model: "small", Effort: "low"}}}
	settings.Chat.Tiers["WORK.LIGHT"] = settings.Chat.Tiers[domain.Light]
	settings.Chat.Tiers["REVIEW.LIGHT"] = settings.Chat.Tiers[domain.Light]
	writer := settings.Workflows[0].Roles[0]
	writer.Role = "writer"
	writer.Mode = "work"
	a := writer
	a.Role = "a"
	a.Mode = "evaluate"
	a.ReportSchema = "evaluation-v2"
	b := a
	b.Role = "b"
	settings.Workflows = append(settings.Workflows, domain.WorkflowSettings{Name: "quick-code", Version: "v2.4", Grade: "lean", BudgetCalls: 3, GateReserve: 2, Roles: []domain.RolePolicy{writer, a, b}, Steps: []domain.WorkflowStep{{Name: "change", Kind: domain.StepWork, Role: "writer", Mutable: true, RequiredRoles: []string{"a", "b"}, Requirements: []string{"update"}, Checks: []domain.CheckSpec{{ID: "content", Version: "1", Command: "content", Required: true, TimeoutMillis: 1000, DefinitionHash: "approved"}}}}})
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
func (*chatFixture) InspectProject(context.Context, domain.ProjectRegistration) (domain.Project, error) {
	return domain.Project{}, domain.ErrUnsupported
}
func (*chatFixture) ExploreGoal(context.Context, domain.Project, string) (domain.ScopeReview, error) {
	scope := domain.AssessScope("", []string{"labels.json"})
	scope.OID = "1111111111111111111111111111111111111111"
	return scope, nil
}
func TestChatReplyAndApproval(t *testing.T) {
	ctx := t.Context()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	f := &chatFixture{action: "question"}
	svc, _ := chatService(t, state, f)
	bindChannel(t, svc, channelScope())
	receive := func(n int64, id, text, to string) domain.ChannelReceptionReceipt {
		t.Helper()
		u := receptionUpdate()
		u.Sequence = n
		u.Envelope.MessageID = id
		u.Envelope.ReplyTo = to
		u.Envelope.Text = text
		u.Envelope.Attachments = nil
		r, e := svc.RecordChannelReception(ctx, "owner", u)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	send := func(r domain.ChannelReceptionReceipt, external string) {
		t.Helper()
		if r.Reason != "chat" {
			t.Fatal(r)
		}
		id := domain.ChannelReplyID(r.Update.Envelope.MessageKey())
		a, e := svc.BeginChannelReply(ctx, "owner", id, 1)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = svc.RecordChannelReply(ctx, "owner", id, domain.ChannelDeliveryObservation{Outcome: "sent", ClaimID: a.ClaimID, ExternalMessageID: external}); e != nil {
			t.Fatal(e)
		}
	}
	send(receive(41, "1", "fix it", ""), "100")
	f.action = "work"
	send(receive(42, "2", "edit labels.json", "100"), "101")
	if r := receive(43, "3", "/approve", "100"); r.RunID != "" {
		t.Fatal("approved previous question")
	}
	r := receive(44, "4", "/approve", "101")
	run, err := state.ReadRun(ctx, r.RunID)
	if err != nil || run.Request.Text != "fix it\nedit labels.json" || run.Request.Chat == nil || run.Request.Goal != domain.GoalValidated || !run.Request.Routing.RiskReviewed {
		t.Fatal(r, run, err)
	}
	if dup := receive(44, "4", "/approve", "101"); dup.RunID != r.RunID || f.calls != 2 {
		t.Fatal(dup, f.calls)
	}
}

type observedHost struct {
	*chatFixture
	inspect func(string)
}

func (h observedHost) DecideObserved(ctx context.Context, id string, p domain.Profile, input []byte, observe func(string, domain.ExecutionUsage)) (domain.ChatDecision, domain.ExecutionUsage, error) {
	d, _, err := h.Decide(ctx, id, p, input)
	usage := domain.ExecutionUsage{InputTokens: domain.KnownInt64{Known: true, Value: 17}, OutputTokens: domain.KnownInt64{Known: true, Value: 5}, SourceKey: "test"}
	observe("total", usage)
	h.inspect(id)
	return d, usage, err
}
func TestPendingHostTiming(t *testing.T) {
	ctx := t.Context()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	registerProject(t, state, "owner", "project", "repo")
	f := &chatFixture{action: "answer"}
	_, evidence := chatService(t, state, f)
	h := observedHost{chatFixture: f}
	h.inspect = func(id string) {
		if err := state.Transact(ctx, func(tx ports.StateTx) error {
			row, e := tx.ReadChat(ctx, id)
			if e != nil {
				return e
			}
			if row.Status != "reserved" || row.Call.Timeline == nil || row.Call.Timeline.Status != "observed" || row.Call.Tokens.Input != nil {
				return domain.ErrConflict
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	svc := testService(state, kernel.WithEvidence(evidence), kernel.WithChatHost(h), kernel.WithChatCapability(domain.ExecutorCapability{Version: "1", Models: []string{"small"}, Efforts: []string{"low"}}))
	for range 2 {
		result, err := svc.Chat(ctx, "owner", "project", "api", "same", "", "first")
		if err != nil || f.calls != 1 || len(result.Ledger.Calls) != 1 || result.Ledger.Input == nil || *result.Ledger.Input != 17 || result.Ledger.Calls[0].Timeline.Status != "verified" {
			t.Fatal(result, err)
		}
	}
}
