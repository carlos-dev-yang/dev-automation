//go:build darwin

package planning_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestFirstInquiryBudgetResumeReclaimsOnlyItsUnchangedPreparedView(t *testing.T) {
	for _, scenario := range []string{"unchanged", "other_preparing", "other_finished"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			compiler, evidence, run, _, _ := fixture(t)
			raw, err := evidence.Read(ctx, run.TrustSources[0].Snapshot)
			if err != nil {
				t.Fatal(err)
			}
			var settings domain.SettingsSnapshot
			if err := domain.DecodeStrict(raw, &settings); err != nil {
				t.Fatal(err)
			}
			settings.Workflows[0].ModelTimeBudgetMillis = 500
			run.TrustSources[0].Snapshot = save(t, evidence, settings)
			state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer state.Close()
			if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, run) }); err != nil {
				t.Fatal(err)
			}
			svc := kernel.New(state, kernel.WithEvidence(evidence), kernel.WithExecutionInputs(compiler))
			source, pinned := preparePinnedFixture(t, ctx, state, svc, run)
			router, err := planning.NewRouter(compiler, "lean")
			if err != nil {
				t.Fatal(err)
			}
			planner := kernel.NewPlanningDriver(svc, router, source)
			if err := planner.Advance(ctx, run.ID); err != nil {
				t.Fatal(err)
			}
			driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil)})
			if _, err := driver.Advance(ctx, run.ID, false); err != nil {
				t.Fatal(err)
			}
			paused, err := state.ReadRun(ctx, run.ID)
			if err != nil || paused.Status != domain.RunWaiting {
				t.Fatal(paused, err)
			}
			before, err := state.ReadWorkspace(ctx, "stable:p")
			if err != nil || before.Reservation != "free" {
				t.Fatal(before, err)
			}
			grant, err := svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "fund-first", ExpectedVersion: paused.Version, AdditionalModelTimeMillis: 500, Reason: "fund original pinned query"})
			if err != nil {
				t.Fatal(err)
			}
			if scenario != "unchanged" {
				other := run
				other.ID = "other-query"
				other.Request.ExternalKey = "other-message"
				other.InputHash = other.Request.Hash()
				if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, other) }); err != nil {
					t.Fatal(err)
				}
				resource, err := state.ReadResource(ctx, "stable:p")
				if err != nil {
					t.Fatal(err)
				}
				next, err := svc.PrepareStableView(ctx, other.ID, "owner", resource.StableView.Spec)
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "other_finished" {
					if err := kernel.NewStableViewDriver(svc, source).PrepareEffect(ctx, next.EffectID); err != nil {
						t.Fatal(err)
					}
					if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.ReleaseStableReservations(ctx, other.ID) }); err != nil {
						t.Fatal(err)
					}
				}
			}
			active, err := svc.ResumeBudgetRun(ctx, run.ID, "owner", grant.Version)
			if scenario != "unchanged" {
				if !errors.Is(err, domain.ErrConflict) {
					t.Fatal("claimed another preparation", active, err)
				}
				current, _ := state.ReadRun(ctx, run.ID)
				budget, _ := svc.ReadRunBudget(ctx, run.ID, "owner")
				if current.Status != domain.RunWaiting || budget.Wait == nil {
					t.Fatal("lost blocked resume", current, budget)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ids, _ := state.FindActionCandidates(ctx, 10)
			claim, err := svc.Claim(ctx, ids[0])
			if err != nil {
				t.Fatal("funded inquiry cannot claim its view", err)
			}
			after, err := state.ReadWorkspace(ctx, "stable:p")
			if err != nil || after.OwnerRunID != run.ID || after.Reservation != "held" || after.Generation != before.Generation {
				t.Fatal("original preparation not reclaimed", after, err)
			}
			var input domain.ArtifactRef
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				var e error
				input, e = tx.ReadArtifact(ctx, claim.Attempt.InputRef)
				return e
			}); err != nil {
				t.Fatal(err)
			}
			loaded, err := contextassembly.LoadStored(ctx, evidence, input)
			if err != nil || !loaded.Manifest.Source.Equal(pinned) {
				t.Fatal("resume replaced original source", loaded.Manifest.Source, err)
			}
		})
	}
}
