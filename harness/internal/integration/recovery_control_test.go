package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestRecoveryOwnerObservesBlockAndExplicitlyRetriesSameBoundary(t *testing.T) {
	for _, scenario := range []string{"restored", "exhausted", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			state, _, run, fs, source := failedDevelopmentGate(t, "queued")
			planner := &automaticRecoveryPlannerFixture{recoveryPlannerFixture: recoveryPlannerFixture{t: t, fs: fs}, source: source, failure: domain.ErrEvidenceUnavailable}
			observer := &targetInspection{target: source.Failure.Candidate.Target}
			service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(planner, observer))
			if err := service.AdvanceDevelopmentRecovery(ctx, run.ID); err != nil {
				t.Fatal(err)
			}
			// Restart before exposing the blocker: the event, not an in-memory error, is authoritative.
			service = testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentRecovery(planner, observer))
			var wakes atomic.Int32
			application := api.NewManaged(service, func() { wakes.Add(1) })
			token := strings.Repeat("o", 32)
			auth, err := protocol.OperatorAuth("owner", token)
			if err != nil {
				t.Fatal(err)
			}
			handler, err := protocol.NewHandler(application, auth)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(handler)
			defer server.Close()
			client, err := protocol.NewClient(server.URL, token)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID}
			response, err := client.Control(ctx, "status", request)
			if err != nil || response.Error != nil {
				t.Fatal(response, err)
			}
			raw, err := json.Marshal(response.Result)
			if err != nil {
				t.Fatal(err)
			}
			var status api.RunStatus
			if err := domain.DecodeStrict(raw, &status); err != nil {
				t.Fatal(err)
			}
			if status.RecoveryBlock == nil || status.RecoveryBlock.BatchID != source.Failure.BatchID || status.RecoveryBlock.Code != domain.ErrEvidenceUnavailable.Error() || status.GateFailure == nil || status.Run.WaitReason != "decision" {
				t.Fatal("blocker missing or unrelated", status)
			}
			before, err := state.ReadBudget(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			attempts, err := state.Attempts(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			request.Version = status.Run.Version
			for _, principal := range []api.Principal{{}, {AttemptToken: "worker"}, {Actor: "intruder"}, {Actor: "owner", AttemptToken: "worker"}} {
				if _, err := application.Control(ctx, "retry_recovery", request, principal); !errors.Is(err, domain.ErrUnauthorized) {
					t.Fatal("retry borrowed identity", principal, err)
				}
			}
			request.Answer = "accept failure"
			if _, err := application.Control(ctx, "retry_recovery", request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
				t.Fatal("retry ignored foreign payload", err)
			}
			request.Answer = ""
			request.Version--
			response, err = client.Control(ctx, "retry_recovery", request)
			if err != nil || response.Error == nil || response.Error.Code != "conflict" {
				t.Fatal("stale retry accepted", response, err)
			}
			request.Version++
			if scenario == "cancelled" {
				if err := service.Cancel(ctx, run.ID, "owner"); err != nil {
					t.Fatal(err)
				}
				response, err = client.Control(ctx, "retry_recovery", request)
				if err != nil || response.Error == nil || response.Error.Code != "conflict" {
					t.Fatal("retry revived cancelled run", response, err)
				}
			} else {
				response, err = client.Control(ctx, "retry_recovery", request)
				if err != nil || response.Error != nil {
					t.Fatal(response, err)
				}
				queued, err := service.InspectRun(ctx, run.ID, "owner")
				if err != nil || queued.Run.WaitReason != "recovery" || queued.RecoveryBlock != nil || queued.GateFailure == nil || planner.calls != 1 || wakes.Load() != 1 {
					t.Fatal("retry allocated or kept stale blocker", queued, planner.calls, err)
				}
				response, err = client.Control(ctx, "retry_recovery", request)
				if err != nil || response.Error == nil {
					t.Fatal("duplicate retry changed queue", response, err)
				}
				planner.failure = nil
				if scenario == "exhausted" {
					planner.failure = domain.ErrRecoveryExhausted
				}
				if err := service.AdvanceDevelopmentRecovery(ctx, run.ID); err != nil {
					t.Fatal(err)
				}
				current, err := service.InspectRun(ctx, run.ID, "owner")
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "exhausted" {
					if current.Run.WaitReason != "decision" || current.RecoveryBlock == nil || current.RecoveryBlock.Code != domain.ErrRecoveryExhausted.Error() {
						t.Fatal("retry bypassed cap or showed old reason", current)
					}
				} else if current.Run.Status != domain.RunActive || current.Run.PlanRevision != run.PlanRevision+1 || current.RecoveryBlock != nil {
					t.Fatal("restored preparation not activated", current)
				}
			}
			after, err := state.ReadBudget(ctx, run.ID)
			if err != nil || after != before {
				t.Fatal("retry reset budget", after, err)
			}
			issued, err := state.Attempts(ctx, run.ID)
			if err != nil || !reflect.DeepEqual(issued, attempts) {
				t.Fatal("retry issued work", issued, err)
			}
		})
	}
}
