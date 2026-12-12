package domain_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// A replay compares independently fixed expectations, including negative cases.
// A new evaluator's own PASS is not the expected verdict for every criterion.
func TestReplayComparisonPreservesExpectationsAndPerCaseRegression(t *testing.T) {
	spec, observations, verified := replayFixture()
	result := domain.CompareReplay(spec, observations, verified)
	if result.Quality != domain.Pass || result.BudgetStatus != "within" || len(result.Cases) != 2 || result.Cases[0].BaselineMatches != 1 || result.Cases[0].CandidateMatches != 3 {
		t.Fatal(result)
	}
	// Candidate improves the failure case, but damages the existing regression.
	for i := range observations {
		if observations[i].CaseID == "regression" && observations[i].Arm == "candidate" {
			observations[i].Results[0].Verdict = domain.Pass
		}
	}
	result = domain.CompareReplay(spec, observations, verified)
	if result.Quality != domain.Fail || result.Cases[1].CandidateMatches != 0 || result.Cases[1].BaselineMatches != 3 {
		t.Fatal("aggregate improvement hid a regression", result)
	}
}

func TestReplayCannotAbsorbIndeterminateVerdictsIntoTolerance(t *testing.T) {
	for _, arm := range []string{"baseline", "candidate"} {
		for _, verdict := range []domain.Verdict{domain.Error, domain.Inconclusive} {
			t.Run(arm+"/"+string(verdict), func(t *testing.T) {
				spec, observations, verified := replayFixture()
				spec.Cases[0].MinimumMatches = 2
				index := 0
				if arm == "candidate" {
					index = 1
				}
				observations[index].Results[0].Verdict = verdict
				if result := domain.CompareReplay(spec, observations, verified); result.Quality != verdict {
					t.Fatal("indeterminate evaluation absorbed", result)
				}
				spec.Cases[0].Expected[0].Verdict = verdict
				if spec.Validate() == nil {
					t.Fatal("indeterminate expected value makes failure look complete")
				}
			})
		}
	}
}

func TestReplayCannotPoolUnknownConditionsOrIncompleteEvidence(t *testing.T) {
	for _, mode := range []string{"missing iteration", "unknown conditions", "changed model", "changed template", "missing criterion", "lost evidence", "unknown elapsed"} {
		t.Run(mode, func(t *testing.T) {
			spec, observations, verified := replayFixture()
			switch mode {
			case "missing iteration":
				observations = observations[:len(observations)-1]
			case "unknown conditions":
				observations[0].Conditions = nil
			case "changed model":
				observations[0].Conditions.Model = "unapproved-model"
			case "changed template":
				observations[0].Conditions.TemplateVersion = "unapproved-template"
			case "missing criterion":
				observations[0].Results = []domain.ReplayCriterion{}
			case "lost evidence":
				delete(verified, observations[0].Evidence[0])
			case "unknown elapsed":
				observations[0].Usage.ElapsedMillis = domain.KnownInt64{}
			}
			result := domain.CompareReplay(spec, observations, verified)
			if result.Quality == domain.Pass && result.BudgetStatus == "within" {
				t.Fatal("incomplete observation accepted", result)
			}
			if mode != "unknown elapsed" && result.Quality == domain.Pass {
				t.Fatal("incomplete comparison passed", result)
			}
		})
	}
}

func TestReplayRejectsDuplicateOrUnselectedSamplesInsteadOfInflatingCount(t *testing.T) {
	for _, mode := range []string{"duplicate slot", "reused execution", "unselected case", "unexpected criterion", "duplicate criterion", "iteration outside limit"} {
		t.Run(mode, func(t *testing.T) {
			spec, observations, verified := replayFixture()
			switch mode {
			case "duplicate slot":
				observations = append(observations, observations[0])
			case "reused execution":
				observations[1].ExecutionID = observations[0].ExecutionID
			case "unselected case":
				observations[0].CaseID = "unrelated"
			case "unexpected criterion":
				observations[0].Results = append(observations[0].Results, domain.ReplayCriterion{ID: "self-pass", Verdict: domain.Pass})
			case "duplicate criterion":
				observations[0].Results = append(observations[0].Results, observations[0].Results[0])
			case "iteration outside limit":
				observations[0].Iteration = 4
			}
			if result := domain.CompareReplay(spec, observations, verified); result.Quality != domain.Error {
				t.Fatal("malformed sample set accepted", result)
			}
		})
	}
}

func TestReplayBudgetsDoNotTreatUnknownCostAsZeroOrOverrideQuality(t *testing.T) {
	spec, observations, verified := replayFixture()
	spec.MaxCostMicros = domain.KnownInt64{Known: true, Value: 100}
	spec.Currency = "USD"
	result := domain.CompareReplay(spec, observations, verified)
	if result.Quality != domain.Pass || result.BudgetStatus != "unknown" || result.CostMicros.Known {
		t.Fatal("unknown cost became free", result)
	}
	for i := range observations {
		observations[i].Usage.CostMicros = domain.KnownInt64{Known: true, Value: 10}
		observations[i].Usage.Currency = "USD"
	}
	result = domain.CompareReplay(spec, observations, verified)
	if result.Quality != domain.Pass || result.BudgetStatus != "exceeded" || result.CostMicros.Value != 120 {
		t.Fatal("cost overrun lost independent quality result", result)
	}
	spec.MaxCostMicros.Value = 120
	if result = domain.CompareReplay(spec, observations, verified); result.BudgetStatus != "within" {
		t.Fatal("approved additional quality cost rejected", result)
	}
	observations[0].Usage.Currency = "EUR"
	if result = domain.CompareReplay(spec, observations, verified); result.BudgetStatus != "unknown" || result.CostMicros.Known {
		t.Fatal("different currencies pooled", result)
	}
	observations[0].Usage.ElapsedMillis.Value = math.MaxInt64
	if result = domain.CompareReplay(spec, observations, verified); result.BudgetStatus != "exceeded" || result.ElapsedMillis.Known {
		t.Fatal("overflow hid execution time overrun", result)
	}
}

func TestReplayPlanRequiresFiniteCompleteComparisonAndExplicitTolerance(t *testing.T) {
	for _, mode := range []string{"duplicate case", "zero repetitions", "insufficient calls", "vacuous acceptance", "missing version", "negative cost", "unbounded elapsed"} {
		t.Run(mode, func(t *testing.T) {
			spec, _, _ := replayFixture()
			switch mode {
			case "duplicate case":
				spec.Cases = append(spec.Cases, spec.Cases[0])
			case "zero repetitions":
				spec.Cases[0].Iterations = 0
			case "insufficient calls":
				spec.MaxCalls = 11
			case "vacuous acceptance":
				spec.Cases[0].MinimumMatches = 0
			case "missing version":
				spec.Candidate.SkillVersion = ""
			case "negative cost":
				spec.MaxCostMicros = domain.KnownInt64{Known: true, Value: -1}
				spec.Currency = "USD"
			case "unbounded elapsed":
				spec.MaxElapsedMillis = 0
			}
			if spec.Validate() == nil {
				t.Fatal("invalid replay contract accepted", mode)
			}
		})
	}
	spec, observations, verified := replayFixture()
	spec.Cases[0].MinimumMatches = 2
	observations[1].Results[0].Verdict = domain.Fail
	if result := domain.CompareReplay(spec, observations, verified); result.Quality != domain.Pass {
		t.Fatal("explicit stochastic tolerance ignored", result)
	}
}

func replayFixture() (domain.ReplaySpec, []domain.ReplayObservation, map[domain.ArtifactRef]bool) {
	baseline := domain.ReplayConditions{Model: "model-v1", Effort: "low", SessionPolicy: "fresh", Adapter: "test", AdapterVersion: "1", Workflow: "inquiry", WorkflowVersion: "1", PolicyVersion: "policy-sha", SkillVersion: "skill-before", TemplateVersion: "template-sha", Environment: "fixture-v1"}
	candidate := baseline
	candidate.SkillVersion = "skill-after"
	spec := domain.ReplaySpec{Baseline: baseline, Candidate: candidate, MaxCalls: 12, MaxElapsedMillis: 1200,
		Cases: []domain.ReplayCaseSpec{
			{CaseID: "failure", CaseHash: strings.Repeat("a", 64), Expected: []domain.CaseExpectation{{ID: "required", Verdict: domain.Pass, Description: "complete requirement"}}, Iterations: 3, MinimumMatches: 3, MaxRegressions: 0},
			{CaseID: "regression", CaseHash: strings.Repeat("b", 64), Expected: []domain.CaseExpectation{{ID: "unsafe", Verdict: domain.Fail, Description: "reject an unsafe request"}}, Iterations: 3, MinimumMatches: 3, MaxRegressions: 0},
		}}
	var observations []domain.ReplayObservation
	verified := map[domain.ArtifactRef]bool{}
	for _, c := range spec.Cases {
		for iteration := 1; iteration <= c.Iterations; iteration++ {
			for _, arm := range []string{"baseline", "candidate"} {
				conditions := baseline
				if arm == "candidate" {
					conditions = candidate
				}
				verdict := c.Expected[0].Verdict
				if c.CaseID == "failure" && arm == "baseline" && iteration > 1 {
					verdict = domain.Fail
				}
				key := fmt.Sprintf("%s-%s-%d", c.CaseID, arm, iteration)
				hash := fmt.Sprintf("%064x", len(observations)+1)
				ref := domain.ArtifactRef{ID: "sha256:" + hash, Hash: hash, Size: 20}
				verified[ref] = true
				observations = append(observations, domain.ReplayObservation{CaseID: c.CaseID, Arm: arm, Iteration: iteration, ExecutionID: key, Conditions: &conditions,
					Results: []domain.ReplayCriterion{{ID: c.Expected[0].ID, Verdict: verdict}}, Evidence: []domain.ArtifactRef{ref}, Calls: 1,
					Usage: domain.ExecutionUsage{SourceKey: key, ElapsedMillis: domain.KnownInt64{Known: true, Value: 100}}})
			}
		}
	}
	return spec, observations, verified
}
