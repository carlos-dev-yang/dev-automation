package integration_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/evolution"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestConfirmedSkillCauseStopsSourceWorkUntilExplicitReviewResume(t *testing.T) {
	for _, allocatedFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "review_before_claim", true: "claim_before_review"}[allocatedFirst], func(t *testing.T) {
			ctx := context.Background()
			state, svc, run := plannedRun(t)
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			evolve := evolution.New(state, fs)
			feedback, err := svc.ReportFeedback(ctx, "owner", "p", "skill-block", domain.FeedbackBody{RunID: run.ID, Category: "skill", Summary: "ambiguous rule", ClaimedEvidenceRefs: []string{}})
			if err != nil {
				t.Fatal(err)
			}
			finding, err := evolve.PromoteFeedback(ctx, "owner", feedback.ID)
			if err != nil {
				t.Fatal(err)
			}
			steps, err := state.FindActionCandidates(ctx, 10)
			if err != nil || len(steps) != 1 {
				t.Fatal(steps, err)
			}
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if allocatedFirst {
				if _, err := svc.Claim(ctx, steps[0]); err != nil {
					t.Fatal(err)
				}
			}
			command := domain.FindingReviewCommand{CommandID: "confirm", ExpectedVersion: finding.Version, Disposition: "confirmed", Cause: "skill", Hypotheses: []domain.CauseHypothesis{{Cause: "skill", Reason: "reproduction identifies missing instruction"}}, Evidence: []domain.ArtifactRef{evidence(t, fs, "reviewed reproduction")}, Severity: domain.Medium, AffectedScope: []string{"skills/example"}, Reason: "confirm at a safe boundary"}
			reviewed, err := evolve.ReviewFinding(ctx, "owner", finding.ID, command)
			if allocatedFirst {
				if !errors.Is(err, domain.ErrConflict) {
					t.Fatal("confirmed a stop boundary while execution owned authority", err)
				}
				current, err := evolve.ReadFinding(ctx, "owner", finding.ID)
				if err != nil || current.Status != "candidate" || current.Version != finding.Version {
					t.Fatal("failed review partially applied", current, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Claim(ctx, steps[0]); !errors.Is(err, domain.ErrSkillReviewRequired) {
				t.Fatal("known skill defect allowed code work", err)
			}
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
			if _, err := driver.Advance(ctx, run.ID, false); err != nil {
				t.Fatal(err)
			}
			paused, err := state.ReadRun(ctx, run.ID)
			if err != nil || paused.Status != domain.RunWaiting || paused.WaitReason != "skill_review" {
				t.Fatal(paused, err)
			}
			for range 3 {
				if _, err := driver.Advance(ctx, run.ID, false); err != nil {
					t.Fatal(err)
				}
			}
			after, err := state.ReadBudget(ctx, run.ID)
			if err != nil || after != before {
				t.Fatal("review wait consumed model calls", before, after, err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil || len(attempts) != 0 {
				t.Fatal(attempts, err)
			}
			if _, err := svc.ResumeSkillReviewRun(ctx, run.ID, "owner", paused.Version); !errors.Is(err, domain.ErrSkillReviewRequired) {
				t.Fatal("confirmed cause bypassed", err)
			}
			common := api.NewManaged(svc, nil)
			auth, err := protocol.OperatorAuth("owner", strings.Repeat("s", 32))
			if err != nil {
				t.Fatal(err)
			}
			handler, err := protocol.NewHandler(common, auth)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(handler)
			defer server.Close()
			client, err := protocol.NewClient(server.URL, strings.Repeat("s", 32))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			response, err := client.Control(ctx, "status", api.ControlRequest{SchemaVersion: "v2", RunID: run.ID})
			if err != nil || response.Error != nil {
				t.Fatal(response, err)
			}
			var inspected api.RunStatus
			encoded, err := domain.EncodeStrict(response.Result)
			if err != nil {
				t.Fatal(err)
			}
			if err := domain.DecodeStrict(encoded, &inspected); err != nil {
				t.Fatal(err)
			}
			if inspected.SkillReview == nil || inspected.SkillReview.ID != finding.ID {
				t.Fatal("blocking cause not observable", inspected)
			}
			request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID, Version: paused.Version}
			response, err = client.Control(ctx, "resume_skill_review", request)
			if err != nil || response.Error == nil || response.Error.Code != "skill_review_required" {
				t.Fatal("public hold cause lost", response, err)
			}
			// A cause correction is distinct from accepting a skill publication.
			command.CommandID, command.ExpectedVersion, command.Disposition, command.Cause = "correct-cause", reviewed.Result.Version, "confirmed", "model"
			command.Hypotheses = []domain.CauseHypothesis{{Cause: "model", Reason: "new evidence shows the existing rule was explicit"}}
			if _, err := evolve.ReviewFinding(ctx, "owner", finding.ID, command); err != nil {
				t.Fatal(err)
			}
			if _, err := driver.Advance(ctx, run.ID, false); err != nil {
				t.Fatal(err)
			}
			still, err := state.ReadRun(ctx, run.ID)
			if err != nil || still.Version != paused.Version || still.Status != domain.RunWaiting {
				t.Fatal("cause correction auto-resumed work", still, err)
			}
			for _, p := range []api.Principal{{Actor: "foreign"}, {Actor: "owner", AttemptToken: "worker"}} {
				if _, err := common.Control(ctx, "resume_skill_review", request, p); !errors.Is(err, domain.ErrUnauthorized) {
					t.Fatal(err)
				}
			}
			if response, err := client.Control(ctx, "resume_skill_review", request); err != nil || response.Error != nil {
				t.Fatal(response, err)
			}
			if _, err := svc.Claim(ctx, steps[0]); err != nil {
				t.Fatal("cleared explicit resume did not restore work", err)
			}
		})
	}
}
