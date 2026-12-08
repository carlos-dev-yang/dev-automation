package integration_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestEvolutionCasePersistsOnlyExplicitSanitizedInputAndKnownSource(t *testing.T) {
	ctx := context.Background()
	state, kernel, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := evolution.New(state, fs)
	report, err := kernel.ReportFeedback(ctx, "owner", "p", "case-source", domain.FeedbackBody{RunID: run.ID, Category: "harness", Summary: "recovery lost state", Details: "private credential-like original content", ClaimedEvidenceRefs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	finding, err := svc.PromoteFeedback(ctx, "owner", report.ID)
	if err != nil {
		t.Fatal(err)
	}
	cmd := domain.CaseCommand{CommandID: "case-one", Finding: domain.FindingVersion{ID: finding.ID, Version: finding.Version}, Name: "lost recovery receipt", Input: "Reproduce recovery with a disposable state store.", RedactionNote: "removed original private content; use synthetic identities", Expected: []domain.CaseExpectation{{ID: "no-second-write", Verdict: domain.Pass, Description: "recovery must not repeat the external write"}}, Environment: "isolated local fixture", ExternalMode: "substituted", Fixtures: []domain.CaseFixtureInput{{Name: "provider-reply", Content: "lost reply then exact remote tip"}}}
	if _, err := svc.CreateCase(ctx, "foreign", "p", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if _, err := evolution.New(&rejectCaseCommit{StateStore: state}, fs).CreateCase(ctx, "owner", "p", cmd); err == nil {
		t.Fatal("case insert failure acknowledged")
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { _, err := tx.FindEvolutionCase(ctx, "p", cmd.CommandID); return err }); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("failed tx left a case receipt", err)
	}
	created, err := svc.CreateCase(ctx, "owner", "p", cmd)
	if err != nil || created.Source.RunID != run.ID || created.Source.PlanRevision != run.PlanRevision || !slices.Contains(created.Source.Missing, "plan_snapshot_unavailable") || !slices.Contains(created.Source.Missing, "attempt_not_selected") {
		t.Fatal(created, err)
	}
	input, err := fs.Read(ctx, created.Input)
	if err != nil || string(input) != cmd.Input || strings.Contains(string(input), "private credential") {
		t.Fatal("source text silently copied", string(input), err)
	}
	fixture, err := fs.Read(ctx, created.Fixtures[0].Body)
	if err != nil || string(fixture) != cmd.Fixtures[0].Content {
		t.Fatal(string(fixture), err)
	}
	if replay, err := evolution.New(state, fs).CreateCase(ctx, "owner", "p", cmd); err != nil || !reflect.DeepEqual(replay, created) {
		t.Fatal(replay, err)
	}
	changed := cmd
	changed.Expected = []domain.CaseExpectation{{ID: "no-second-write", Verdict: domain.Fail, Description: "changed expected verdict"}}
	if _, err := svc.CreateCase(ctx, "owner", "p", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("case expectation overwritten", err)
	}
	changed = cmd
	changed.CommandID = "wrong-revision"
	changed.Finding.Version++
	if _, err := svc.CreateCase(ctx, "owner", "p", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	if _, err := svc.ReadCase(ctx, "foreign", created.ID); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	stored, err := svc.ReadCase(ctx, "owner", created.ID)
	if err != nil || !reflect.DeepEqual(stored, created) {
		t.Fatal(stored, err)
	}
	before, _ := state.ReadBudget(ctx, run.ID)
	if _, err := svc.PrepareReplay(ctx, "owner", created.ID); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("unsupported replay became executable", err)
	}
	after, _ := state.ReadBudget(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	if before != after || len(attempts) != 0 {
		t.Fatal("case allocated hidden work", before, after, attempts)
	}
}

func TestEvolutionCaseSelectionUsesProposalFindingVersions(t *testing.T) {
	ctx := context.Background()
	state, kernel, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	svc := evolution.New(state, fs)
	var selected domain.FindingVersion
	var expectedID string
	for _, name := range []string{"related", "unrelated"} {
		report, err := kernel.ReportFeedback(ctx, "owner", "p", name, domain.FeedbackBody{RunID: run.ID, Category: "process", Summary: name, Details: "owner observation", ClaimedEvidenceRefs: []string{}})
		if err != nil {
			t.Fatal(err)
		}
		f, err := svc.PromoteFeedback(ctx, "owner", report.ID)
		if err != nil {
			t.Fatal(err)
		}
		c, err := svc.CreateCase(ctx, "owner", "p", domain.CaseCommand{CommandID: name, Finding: domain.FindingVersion{ID: f.ID, Version: f.Version}, Name: name, Input: "sanitized reproduction", RedactionNote: "synthetic input only", Expected: []domain.CaseExpectation{{ID: "result", Verdict: domain.Pass, Description: "meet independent acceptance criterion"}}, Environment: "local fixture", ExternalMode: "none", Fixtures: []domain.CaseFixtureInput{}})
		if err != nil {
			t.Fatal(err)
		}
		if name == "related" {
			selected = domain.FindingVersion{ID: f.ID, Version: f.Version}
			expectedID = c.ID
		}
	}
	p, err := svc.Propose(ctx, "owner", "p", domain.ImprovementProposalCommand{CommandID: "proposal", Findings: []domain.FindingVersion{selected}, Kind: "control", Paths: []string{"harness"}, Hypothesis: "bounded remediation", ExpectedBenefit: "reduce repeated work", MaxCalls: 2, Reason: "investigate related failure"})
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.RelatedCases(ctx, "owner", p.ID, "")
	if err != nil || len(page.Cases) != 1 || page.Cases[0].ID != expectedID || page.HasMore {
		t.Fatal("unrelated golden cases selected", page, err)
	}
	next, err := svc.RelatedCases(ctx, "owner", p.ID, page.NextID)
	if err != nil || len(next.Cases) != 0 {
		t.Fatal(next, err)
	}
	if _, err := svc.RelatedCases(ctx, "foreign", p.ID, ""); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
}

type rejectCaseCommit struct{ ports.StateStore }
type rejectCaseCommitTx struct{ ports.StateTx }

func (s *rejectCaseCommit) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectCaseCommitTx{tx}) })
}
func (t rejectCaseCommitTx) InsertEvolutionCase(ctx context.Context, c domain.EvolutionCase) error {
	if err := t.StateTx.InsertEvolutionCase(ctx, c); err != nil {
		return err
	}
	return errors.New("case receipt commit failed")
}
