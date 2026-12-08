package integration_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestEvolutionKeepsReportedCategorySeparateFromReviewedCause(t *testing.T) {
	ctx := context.Background()
	state, kernel, run := plannedRun(t)
	fs, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := evolution.New(state, fs)
	body := domain.FeedbackBody{RunID: run.ID, Category: "skill", Summary: "worker ignored the documented limit", Details: "May be a rule or execution problem", ClaimedEvidenceRefs: []string{"unverified:log"}}
	feedback, err := kernel.ReportFeedback(ctx, "owner", "p", "observed", body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PromoteFeedback(ctx, "foreign", feedback.ID); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	finding, err := svc.PromoteFeedback(ctx, "owner", feedback.ID)
	if err != nil || finding.Status != "candidate" || finding.ConfirmedCause != "" || len(finding.Hypotheses) != 0 || finding.Source.ID != feedback.ID || finding.Source.Body.Category != "skill" {
		t.Fatal(finding, err)
	}
	duplicate, err := evolution.New(state, fs).PromoteFeedback(ctx, "owner", feedback.ID)
	if err != nil || duplicate.ID != finding.ID {
		t.Fatal("source duplicated after reconstruction", duplicate, err)
	}
	linked, err := kernel.ReadFeedback(ctx, feedback.ID, "owner")
	if err != nil || linked.Status != "triaged" {
		t.Fatal("source inbox lost triage state", linked, err)
	}
	proof := evidence(t, fs, "Reproduction: explicit correct rule, model emitted forbidden operation; no rule ambiguity found.")
	command := domain.FindingReviewCommand{CommandID: "review-model", ExpectedVersion: finding.Version, Disposition: "confirmed", Cause: "model", Hypotheses: []domain.CauseHypothesis{{Cause: "model", Reason: "reproduction violates the explicit rule"}, {Cause: "skill", Reason: "considered then excluded by reproduction"}}, Evidence: []domain.ArtifactRef{proof}, Severity: domain.Medium, AffectedScope: []string{"worker-execution"}, Reason: "human reviewed reproduction and existing rule"}
	if _, err := svc.ReviewFinding(ctx, "foreign", finding.ID, command); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	missing := command
	missing.Evidence = []domain.ArtifactRef{}
	if _, err := svc.ReviewFinding(ctx, "owner", finding.ID, missing); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("confirmed without evidence", err)
	}
	broken := evolution.New(&rejectFindingReview{StateStore: state}, fs)
	if _, err := broken.ReviewFinding(ctx, "owner", finding.ID, command); err == nil {
		t.Fatal("receipt failure acknowledged")
	}
	unchanged, err := svc.ReadFinding(ctx, "owner", finding.ID)
	if err != nil || unchanged.Version != finding.Version || unchanged.Status != "candidate" {
		t.Fatal("failed review partially applied", unchanged, err)
	}
	missingFS, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := evolution.New(state, missingFS).ReviewFinding(ctx, "owner", finding.ID, command); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("missing evidence confirmed cause", err)
	}
	decision, err := svc.ReviewFinding(ctx, "owner", finding.ID, command)
	if err != nil || decision.Actor != "owner" || decision.Result.ConfirmedCause != "model" || decision.Result.Source.Body.Category != "skill" {
		t.Fatal(decision, err)
	}
	changed := command
	changed.Reason = "different payload"
	if _, err := svc.ReviewFinding(ctx, "owner", finding.ID, changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("review overwritten", err)
	}
	changed.CommandID = "stale"
	if _, err := svc.ReviewFinding(ctx, "owner", finding.ID, changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale review accepted", err)
	}
	// A later review may correct a cause; it must preserve the original decision.
	correction := command
	correction.CommandID, correction.ExpectedVersion = "reconsider", decision.Result.Version
	correction.Disposition, correction.Cause = "hypothesis", ""
	correction.Reason = "new environmental information needs investigation"
	correction.Hypotheses = []domain.CauseHypothesis{{Cause: "environment", Reason: "configuration changed outside the Run"}}
	later, err := svc.ReviewFinding(ctx, "owner", finding.ID, correction)
	if err != nil || later.Result.ConfirmedCause != "" || later.Result.Status != "hypothesis" {
		t.Fatal(later, err)
	}
	replay, err := evolution.New(state, fs).ReviewFinding(ctx, "owner", finding.ID, command)
	if err != nil || !reflect.DeepEqual(replay, decision) {
		t.Fatal("old command did not return original decision", replay, err)
	}
	current, err := svc.ReadFinding(ctx, "owner", finding.ID)
	if err != nil || current.Version != later.Result.Version || current.Status != "hypothesis" {
		t.Fatal(current, err)
	}
	history, err := svc.FindingHistory(ctx, "owner", finding.ID, 0)
	if err != nil || len(history.Reviews) != 2 || history.Reviews[0].Result.ConfirmedCause != "model" || history.Reviews[1].Result.Status != "hypothesis" {
		t.Fatal("decision history lost", history, err)
	}
	page, err := svc.FindingHistory(ctx, "owner", finding.ID, decision.Result.Version)
	if err != nil || len(page.Reviews) != 1 || page.NextVersion != later.Result.Version {
		t.Fatal("history cursor incorrect", page, err)
	}
	observed, _ := state.ReadRun(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	effects, _ := state.RunEffects(ctx, run.ID)
	if observed.Version != run.Version || len(attempts) != 0 || len(effects) != 0 {
		t.Fatal("triage launched work or changed source Run", observed, attempts, effects)
	}
}

func TestEvolutionProposalBindsSeveralFindingVersionsWithoutApprovingChanges(t *testing.T) {
	ctx := context.Background()
	state, kernel, run := plannedRun(t)
	svc := evolution.New(state, nil)
	refs := []domain.FindingVersion{}
	for _, id := range []string{"first", "second"} {
		r, err := kernel.ReportFeedback(ctx, "owner", "p", id, domain.FeedbackBody{RunID: run.ID, Category: "harness", Summary: id, Details: "needs investigation", ClaimedEvidenceRefs: []string{}})
		if err != nil {
			t.Fatal(err)
		}
		f, err := svc.PromoteFeedback(ctx, "owner", r.ID)
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, domain.FindingVersion{ID: f.ID, Version: f.Version})
	}
	command := domain.ImprovementProposalCommand{CommandID: "control-proposal", Findings: refs, Kind: "control", Paths: []string{"harness/internal/kernel"}, Hypothesis: "explicit process retirement may reduce leaked commands", ExpectedBenefit: "bounded recovery without repeating writes", MaxCalls: 3, Reason: "investigate the related observations"}
	p, err := svc.Propose(ctx, "owner", "p", command)
	if err != nil || p.Status != "proposed" || len(p.Command.Findings) != 2 {
		t.Fatal(p, err)
	}
	if _, err := svc.Propose(ctx, "foreign", "p", command); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if replay, err := evolution.New(state, nil).Propose(ctx, "owner", "p", command); err != nil || !reflect.DeepEqual(replay, p) {
		t.Fatal(replay, err)
	}
	other := command
	other.CommandID = "another-hypothesis"
	other.Hypothesis = "environment cleanup policy may explain both reports"
	if p2, err := svc.Propose(ctx, "owner", "p", other); err != nil || p2.ID == p.ID {
		t.Fatal("many-to-many link lost", p2, err)
	}
	invalid := command
	invalid.CommandID, invalid.Kind = "skill-escape", "skill"
	if _, err := svc.Propose(ctx, "owner", "p", invalid); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("skill proposal accepted harness paths", err)
	}
	invalid = command
	invalid.CommandID = "duplicate-source"
	invalid.Findings = []domain.FindingVersion{refs[0], refs[0]}
	if _, err := svc.Propose(ctx, "owner", "p", invalid); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal(err)
	}
	invalid = command
	invalid.CommandID = "wrong-version"
	invalid.Findings = []domain.FindingVersion{{ID: refs[0].ID, Version: refs[0].Version + 1}}
	if _, err := svc.Propose(ctx, "owner", "p", invalid); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	if _, err := svc.ReadProposal(ctx, "foreign", p.ID); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	stored, err := svc.ReadProposal(ctx, "owner", p.ID)
	if err != nil || !reflect.DeepEqual(stored, p) {
		t.Fatal(stored, err)
	}
	observed, _ := state.ReadRun(ctx, run.ID)
	attempts, _ := state.Attempts(ctx, run.ID)
	if observed.Version != run.Version || len(attempts) != 0 {
		t.Fatal("proposal executed or approved change", observed, attempts)
	}
}

type rejectFindingReview struct{ ports.StateStore }
type rejectFindingReviewTx struct{ ports.StateTx }

func (s *rejectFindingReview) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectFindingReviewTx{tx}) })
}
func (rejectFindingReviewTx) InsertFindingReview(context.Context, domain.FindingReview) error {
	return errors.New("review receipt unavailable")
}
