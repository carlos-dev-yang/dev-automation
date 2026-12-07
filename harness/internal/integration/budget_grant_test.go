package integration_test

import (
	"context"
	"errors"
	"math"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestBudgetGrantIsOwnerApprovedIdempotentAndDoesNotResume(t *testing.T) {
	ctx := context.Background()
	store, svc, run := plannedRun(t)
	// A waiting Run with already spent calls and an unknown duration reservation.
	err := store.Transact(ctx, func(tx ports.StateTx) error {
		if err := tx.WriteBudget(ctx, run.ID, domain.Budget{Limit: 5, Spent: 3, Reserved: 1, GateReserve: 2}); err != nil {
			return err
		}
		if err := tx.WriteModelTimeBudget(ctx, run.ID, domain.Budget{Limit: 5000, Spent: 3200, Reserved: 1000, GateReserve: 2000}); err != nil {
			return err
		}
		run.Status, run.WaitReason = domain.RunWaiting, "cleanup_required"
		return tx.CASRun(ctx, run, run.Version)
	})
	if err != nil {
		t.Fatal(err)
	}
	run.Version++
	cmd := domain.BudgetGrantCommand{CommandID: "grant-one", ExpectedVersion: run.Version, AdditionalCalls: 2, AdditionalModelTimeMillis: 2000, Reason: "approve another bounded correction"}
	if _, err := svc.GrantRunBudget(ctx, run.ID, "foreign", cmd); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan domain.BudgetGrantRecord, 2)
	errs := make(chan error, 2)
	for range 2 {
		wg.Go(func() { result, err := svc.GrantRunBudget(ctx, run.ID, "owner", cmd); results <- result; errs <- err })
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var first domain.BudgetGrantRecord
	for r := range results {
		if first.Command.CommandID == "" {
			first = r
		} else if first != r {
			t.Fatal("replay changed approval", first, r)
		}
	}
	// A new Service instance must return the original approval after the version changed.
	recovered := testService(store)
	replay, err := recovered.GrantRunBudget(ctx, run.ID, "owner", cmd)
	if err != nil || replay != first {
		t.Fatal(replay, err)
	}
	changed := cmd
	changed.AdditionalCalls++
	if _, err := recovered.GrantRunBudget(ctx, run.ID, "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("id reused for new grant", err)
	}
	budget, err := recovered.ReadRunBudget(ctx, run.ID, "owner")
	if err != nil || budget.Calls != (domain.Budget{Limit: 7, Spent: 3, Reserved: 1, GateReserve: 2}) || budget.ModelTimeMillis != (domain.Budget{Limit: 7000, Spent: 3200, Reserved: 1000, GateReserve: 2000}) || len(budget.Grants) != 1 {
		t.Fatal("grant reset usage or replayed increment", budget, err)
	}
	current, err := store.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunWaiting || current.WaitReason != "cleanup_required" || current.Version != run.Version+1 || current.PlanRevision != run.PlanRevision {
		t.Fatal("grant resumed or rewrote plan", current, err)
	}
	attempts, _ := store.Attempts(ctx, run.ID)
	if len(attempts) != 0 {
		t.Fatal("grant allocated work")
	}
	tooLarge := cmd
	tooLarge.CommandID = "overflow"
	tooLarge.ExpectedVersion = current.Version
	tooLarge.AdditionalCalls = math.MaxInt64
	if _, err := recovered.GrantRunBudget(ctx, run.ID, "owner", tooLarge); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatal("overflow", err)
	}
	stale := cmd
	stale.CommandID = "stale"
	if _, err := recovered.GrantRunBudget(ctx, run.ID, "owner", stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale approval", err)
	}
	if err := svc.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	current, _ = store.ReadRun(ctx, run.ID)
	changed.CommandID = "after-cancel"
	changed.ExpectedVersion = current.Version
	if _, err := recovered.GrantRunBudget(ctx, run.ID, "owner", changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled approval", err)
	}
}

func TestBudgetGrantHTTPRejectsWorkerAndPreservesLegacyBound(t *testing.T) {
	ctx := context.Background()
	store, svc, run := plannedRun(t)
	app := api.NewManaged(svc, nil)
	auth := func(_ context.Context, token string) (api.Principal, error) {
		if token == "owner" {
			return api.Principal{Actor: "owner"}, nil
		}
		return api.Principal{AttemptToken: token}, nil
	}
	h, err := protocol.NewHandler(app, auth)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"schema_version":"v2","run_id":"` + string(run.ID) + `","budget_grant":{"command_id":"operator-grant","expected_version":` + strconv.FormatInt(run.Version, 10) + `,"additional_calls":1,"additional_model_time_millis":0,"reason":"one extra attempt"}}`
	send := func(token string) int {
		r := httptest.NewRequest("POST", "/v1/run/grant_budget", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if code := send("worker-token"); code != 403 {
		t.Fatal("worker increased budget", code)
	}
	server := httptest.NewServer(h)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var request api.ControlRequest
	if err := domain.DecodeStrict([]byte(body), &request); err != nil {
		t.Fatal(err)
	}
	response, err := client.Control(ctx, "grant_budget", request)
	if err != nil || response.Error != nil {
		t.Fatal("owner grant", response, err)
	}
	b, err := svc.ReadRunBudget(ctx, run.ID, "owner")
	if err != nil || b.Calls.Limit != 6 || b.ModelTimeMode != "legacy_call_deadline_bound" {
		t.Fatal(b, err)
	}
	r, _ := store.ReadRun(ctx, run.ID)
	_, err = svc.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "add-time", ExpectedVersion: r.Version, AdditionalModelTimeMillis: 1000, Reason: "cannot invent an old reservation ledger"})
	if !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("legacy time enabled without old reservations", err)
	}
}
