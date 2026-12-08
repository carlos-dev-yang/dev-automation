package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestChildRunsShareParentAdmissionAndCancellation(t *testing.T) {
	ctx := context.Background()
	state, svc, parent := plannedRun(t)
	a, sa := budgetChild(t, state, svc, parent.ID, "child-a")
	b, sb := budgetChild(t, state, svc, parent.ID, "child-b")
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		return tx.WriteBudget(ctx, parent.ID, domain.Budget{Limit: 5, Spent: 2, GateReserve: 2})
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, step := range []domain.StepID{sa, sb} {
		wg.Go(func() { _, err := svc.Claim(ctx, step); results <- err })
	}
	wg.Wait()
	close(results)
	success, rejected := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, domain.ErrBudgetExhausted) {
			rejected++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || rejected != 1 {
		t.Fatal("independent child budgets bypassed parent", success, rejected)
	}
	root, _ := state.ReadBudget(ctx, parent.ID)
	ba, _ := state.ReadBudget(ctx, a.ID)
	bb, _ := state.ReadBudget(ctx, b.ID)
	if root.Reserved != 1 || ba.Reserved+bb.Reserved != 1 {
		t.Fatal("partial reservation survived", root, ba, bb)
	}
	blocked, step := a, sa
	if ba.Reserved != 0 {
		blocked, step = b, sb
	}
	if _, err := svc.GrantRunBudget(ctx, blocked.ID, "owner", domain.BudgetGrantCommand{CommandID: "child-only", ExpectedVersion: blocked.Version, AdditionalCalls: 100, Reason: "raise only local ceiling"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, step); !errors.Is(err, domain.ErrBudgetExhausted) {
		t.Fatal("child grant refilled parent", err)
	}
	if err := svc.Cancel(ctx, parent.ID, "foreign"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, parent.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []domain.RunID{parent.ID, a.ID, b.ID} {
		r, err := state.ReadRun(ctx, id)
		if err != nil || !r.CancelRequested || r.Status != domain.RunStopping {
			t.Fatal("cancel missed owned child", r, err)
		}
	}
	if _, err := svc.Claim(ctx, step); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled family allocated", err)
	}
	root, _ = state.ReadBudget(ctx, parent.ID)
	if root.Reserved != 1 {
		t.Fatal("cancel freed unresolved execution", root)
	}
}

func TestChildBudgetSettlementAndEvaluatorPairAreAtomicAcrossParent(t *testing.T) {
	for _, mode := range []string{"measured", "unknown", "not_started"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			state, _, parent := plannedRun(t)
			fs, err := evidencefs.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer fs.Close()
			svc := testService(state, kernel.WithEvidence(fs))
			if err := state.Transact(ctx, func(tx ports.StateTx) error {
				return tx.WriteModelTimeBudget(ctx, parent.ID, domain.Budget{Limit: 4000, GateReserve: 2000})
			}); err != nil {
				t.Fatal(err)
			}
			child, step := budgetChild(t, state, svc, parent.ID, "settlement-child")
			claim, err := svc.Claim(ctx, step)
			if err != nil {
				t.Fatal(err)
			}
			effects, _ := state.PendingEffects(ctx, 10)
			if _, err := svc.BeginStart(ctx, effects[0].ID); err != nil {
				t.Fatal(err)
			}
			observation := domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fixture", StartIdentity: "owned"}}
			if mode == "not_started" {
				observation = domain.StartObservation{Outcome: "not_started"}
			}
			if err := svc.RecordStart(ctx, effects[0].ID, observation); err != nil {
				t.Fatal(err)
			}
			if mode != "not_started" {
				if err := svc.RecordStopped(ctx, claim.Attempt.ID); err != nil {
					t.Fatal(err)
				}
			}
			ref := evidence(t, fs, "child output and process duration")
			if err := svc.RegisterEvidence(ctx, ref); err != nil {
				t.Fatal(err)
			}
			result := domain.CollectedResult{CleanupComplete: true, OutputRef: ref.ID, TranscriptRef: ref.ID}
			if mode == "measured" {
				result.Usage = domain.ExecutionUsage{SourceKey: "process", ElapsedMillis: domain.KnownInt64{Known: true, Value: 200}}
				failing := testService(rejectParentBudgetWrite{StateStore: state, parent: parent.ID}, kernel.WithEvidence(fs))
				if err := failing.RecordCollected(ctx, claim.Attempt.ID, result); err == nil {
					t.Fatal("parent settlement failure acknowledged")
				}
				root, _ := state.ReadBudget(ctx, parent.ID)
				local, _ := state.ReadBudget(ctx, child.ID)
				if root.Reserved != 1 || local.Reserved != 1 || root.Spent != 0 || local.Spent != 0 {
					t.Fatal("partial collection settled", root, local)
				}
			}
			for range 2 {
				if err := svc.RecordCollected(ctx, claim.Attempt.ID, result); err != nil {
					t.Fatal(err)
				}
			}
			root, err := svc.ReadRunBudget(ctx, parent.ID, "owner")
			if err != nil {
				t.Fatal(err)
			}
			local, err := svc.ReadRunBudget(ctx, child.ID, "owner")
			if err != nil {
				t.Fatal(err)
			}
			if local.Parent == nil || local.Parent.RunID != parent.ID || local.Parent.Calls != root.Calls || local.Parent.ModelTimeMillis != root.ModelTimeMillis {
				t.Fatal("parent limit invisible to child", local)
			}
			if root.Calls.Spent != local.Calls.Spent || root.Calls.Reserved != local.Calls.Reserved || root.ModelTimeMillis.Spent != local.ModelTimeMillis.Spent || root.ModelTimeMillis.Reserved != local.ModelTimeMillis.Reserved {
				t.Fatal("settlement split", root, local)
			}
			if mode == "unknown" {
				if root.Calls.Spent != 1 || root.ModelTimeMillis.Reserved != 1000 {
					t.Fatal("unknown treated as zero", root)
				}
				return
			}
			if mode == "not_started" {
				if root.Calls.Spent != 0 || root.Calls.Reserved != 0 || root.ModelTimeMillis.Reserved != 0 {
					t.Fatal(root)
				}
				return
			}
			if root.Calls.Spent != 1 || root.ModelTimeMillis.Spent != 200 || root.ModelTimeMillis.Reserved != 0 {
				t.Fatal("duplicate collection charged twice", root)
			}
			if err := svc.CaptureCandidate(ctx, claim.Attempt.ID, domain.CandidateObservation{OwnershipKnown: true, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref.ID, ContentHash: ref.Hash}}, Body: ref, Manifest: ref, Report: ref}); err != nil {
				t.Fatal(err)
			}
			batch, err := svc.BeginVerification(ctx, step)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.AllocateEvaluators(ctx, batch.ID); !errors.Is(err, domain.ErrBudgetExhausted) {
				t.Fatal("child gate consumed parent gate reserve", err)
			}
			still, _ := svc.ReadRunBudget(ctx, parent.ID, "owner")
			attempts, _ := state.Attempts(ctx, child.ID)
			if still.Calls != root.Calls || still.ModelTimeMillis != root.ModelTimeMillis || len(attempts) != 1 {
				t.Fatal("partial evaluator pair reserved", still, attempts)
			}
			current, _ := state.ReadRun(ctx, parent.ID)
			if _, err := svc.GrantRunBudget(ctx, parent.ID, "owner", domain.BudgetGrantCommand{CommandID: "parent-time", ExpectedVersion: current.Version, AdditionalModelTimeMillis: 200, Reason: "fund pair within original goal"}); err != nil {
				t.Fatal(err)
			}
			if pair, err := svc.AllocateEvaluators(ctx, batch.ID); err != nil || len(pair) != 2 {
				t.Fatal(pair, err)
			}
			still, _ = svc.ReadRunBudget(ctx, parent.ID, "owner")
			if still.Calls.Reserved != 2 || still.ModelTimeMillis.Reserved != 2000 {
				t.Fatal(still)
			}
		})
	}
}

type rejectParentBudgetWrite struct {
	ports.StateStore
	parent domain.RunID
}
type rejectParentBudgetTx struct {
	ports.StateTx
	parent domain.RunID
}

func (s rejectParentBudgetWrite) Transact(ctx context.Context, fn func(ports.StateTx) error) error {
	return s.StateStore.Transact(ctx, func(tx ports.StateTx) error { return fn(rejectParentBudgetTx{tx, s.parent}) })
}
func (t rejectParentBudgetTx) WriteBudget(ctx context.Context, id domain.RunID, b domain.Budget) error {
	if err := t.StateTx.WriteBudget(ctx, id, b); err != nil {
		return err
	}
	if id == t.parent {
		return errors.New("parent budget write commit lost")
	}
	return nil
}

func TestChildBudgetResumeChecksBothCeilings(t *testing.T) {
	ctx := context.Background()
	state, svc, parent := plannedRun(t)
	child, step := budgetChild(t, state, svc, parent.ID, "resume-child")
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		return tx.WriteBudget(ctx, parent.ID, domain.Budget{Limit: 5, Spent: 3, GateReserve: 2})
	}); err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewRunDriver(svc, kernel.RunDrivers{Execution: kernel.NewExecutionDriver(svc, nil), Verification: kernel.NewVerificationDriver(svc, nil, nil)})
	if _, err := driver.Advance(ctx, child.ID, false); err != nil {
		t.Fatal(err)
	}
	paused, _ := state.ReadRun(ctx, child.ID)
	if paused.Status != domain.RunWaiting || paused.WaitReason != "budget" {
		t.Fatal("parent shortage did not become durable wait", paused)
	}
	grant, err := svc.GrantRunBudget(ctx, child.ID, "owner", domain.BudgetGrantCommand{CommandID: "local-only", ExpectedVersion: paused.Version, AdditionalCalls: 1, Reason: "local ceiling only"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeBudgetRun(ctx, child.ID, "owner", grant.Version); !errors.Is(err, domain.ErrBudgetExhausted) {
		t.Fatal("unfunded parent resumed child", err)
	}
	root, _ := state.ReadRun(ctx, parent.ID)
	if _, err := svc.GrantRunBudget(ctx, parent.ID, "owner", domain.BudgetGrantCommand{CommandID: "parent", ExpectedVersion: root.Version, AdditionalCalls: 1, Reason: "fund bounded follow-up"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeBudgetRun(ctx, child.ID, "owner", grant.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, step); err != nil {
		t.Fatal(err)
	}
}

func TestChildIntakePreservesParentApprovalAndRejectsRelinking(t *testing.T) {
	ctx := context.Background()
	state, svc, parent := plannedRun(t)
	req := domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Source: "cli", ExternalKey: "linked", Text: "bounded follow-up", Goal: domain.GoalAnswer,
		BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: "charge original goal"}}
	bad := req
	other := *req.BudgetParent
	other.ExpectedVersion++
	bad.BudgetParent = &other
	if _, err := svc.Submit(ctx, bad); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	created, err := svc.Submit(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := svc.Submit(ctx, req); err != nil || again.ID != created.ID {
		t.Fatal(again, err)
	}
	bad = req
	bad.BudgetParent = nil
	if _, err := svc.Submit(ctx, bad); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("lineage removed on replay", err)
	}
	bad = req
	bad.ExternalKey = "nested"
	bad.BudgetParent = &domain.BudgetParent{RunID: created.ID, ExpectedVersion: created.Version, Reason: "nested automatic loop"}
	if _, err := svc.Submit(ctx, bad); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("implicit recursive budget tree admitted", err)
	}
	stored, _ := state.ReadRun(ctx, created.ID)
	if stored.Request.BudgetParent == nil || *stored.Request.BudgetParent != *req.BudgetParent {
		t.Fatal(stored)
	}
}

func budgetChild(t *testing.T, state *sqlite.Store, svc *kernel.Service, parent domain.RunID, key string) (domain.Run, domain.StepID) {
	t.Helper()
	ctx := context.Background()
	current, err := state.ReadRun(ctx, parent)
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Source: "cli", ExternalKey: key, Text: "bounded follow-up", Goal: domain.GoalAnswer, BudgetParent: &domain.BudgetParent{RunID: parent, ExpectedVersion: current.Version, Reason: "charge original goal"}})
	if err != nil {
		t.Fatal(err)
	}
	plan := domain.Plan{Workflow: "quick-code", Version: "v2.4", ContractHash: "sha256:contract", InputRef: "snapshot:approved", BudgetCalls: 10, GateReserve: 2, ModelTimeBudgetMillis: 5000, ModelTimeGateReserveMillis: 2000, Steps: []domain.StepSpec{{Name: "investigate", Kind: domain.StepWork, Role: "worker", TimeoutMillis: 1000, RequiredRoles: []string{"a", "b"}}}}
	child, err = svc.SetPlan(ctx, child.ID, "owner", child.Version, plan)
	if err != nil {
		t.Fatal(err)
	}
	var steps []domain.Step
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		steps, err = tx.ReadSteps(ctx, child.ID, child.PlanRevision)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return child, steps[0].ID
}
