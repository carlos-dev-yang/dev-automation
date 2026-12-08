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
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
)

func TestDevelopmentOwnerReviewsFixedPlanThenApprovesExactVersionThroughHTTP(t *testing.T) {
	ctx := context.Background()
	state, initial, run, fs, gate := acceptedDevelopmentPlanning(t)
	run, err := state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initial.GrantRunBudget(ctx, run.ID, "owner", domain.BudgetGrantCommand{CommandID: "capacity", ExpectedVersion: run.Version, AdditionalCalls: 5, Reason: "execute reviewed blueprint"}); err != nil {
		t.Fatal(err)
	}
	run, err = state.ReadRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "owner"}))
	waiting, err := service.AwaitDevelopmentApproval(ctx, run.ID)
	if err != nil || waiting.Status != domain.RunWaiting || waiting.WaitReason != "approval" || waiting.Version != run.Version+1 || waiting.PlanRevision != run.PlanRevision {
		t.Fatal("owner plan did not enter durable approval wait", waiting, err)
	}
	service = testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "owner"}))
	repeated, err := service.AwaitDevelopmentApproval(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(repeated, waiting) {
		t.Fatal("restart changed pending approval", repeated, err)
	}
	run = waiting
	if _, err := service.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("approval wait completed Run")
	}
	ids, err := state.FindActionCandidates(ctx, 10)
	if err != nil || len(ids) != 0 {
		t.Fatal("approval wait offered work", ids, err)
	}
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
	before, err := state.ReadBudget(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	request := api.ControlRequest{SchemaVersion: "v2", RunID: run.ID}
	response, err := client.Control(ctx, "blueprint_review", request)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	raw, err := json.Marshal(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	var review domain.DevelopmentReview
	if err := domain.DecodeStrict(raw, &review); err != nil {
		t.Fatal(err)
	}
	frame, err := fs.Read(ctx, review.Source.Frame.Body)
	if err != nil {
		t.Fatal(err)
	}
	blueprint, err := fs.Read(ctx, review.Source.Blueprint.Body)
	if err != nil {
		t.Fatal(err)
	}
	if review.RunID != run.ID || review.RunVersion != run.Version || review.PlanRevision != run.PlanRevision || review.ApprovalMode != "owner" || review.FrameBody != string(frame) || review.BlueprintBody != string(blueprint) || review.Source.GateBatchID != gate.ID || review.Source.GateBatchVersion != gate.Version {
		t.Fatal("review lost exact public plan or approval source", review)
	}
	unchanged, err := state.ReadRun(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(unchanged, run) || wakes.Load() != 0 {
		t.Fatal("read changed execution", unchanged, wakes.Load(), err)
	}
	command := domain.DevelopmentCommand{CommandID: "approved-blueprint", ExpectedVersion: review.RunVersion, GateBatchID: review.Source.GateBatchID, GateBatchVersion: review.Source.GateBatchVersion, Target: review.Source.Blueprint.Candidate.Target}
	request.Development = &command
	for _, principal := range []api.Principal{{}, {AttemptToken: "worker"}, {Actor: "intruder"}, {Actor: "owner", AttemptToken: "worker"}} {
		if _, err := application.Control(ctx, "approve_blueprint", request, principal); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("approval borrowed identity", principal, err)
		}
	}
	for _, action := range []string{"blueprint_review", "cancel", "status"} {
		if _, err := application.Control(ctx, action, request, api.Principal{Actor: "owner"}); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal("approval payload ignored by other action", action, err)
		}
	}
	command.ExpectedVersion--
	response, err = client.Control(ctx, "approve_blueprint", request)
	if err != nil || response.Error == nil || response.Error.Code != "conflict" {
		t.Fatal("stale approval accepted", response, err)
	}
	command.ExpectedVersion++
	response, err = client.Control(ctx, "approve_blueprint", request)
	if err != nil || response.Error != nil {
		t.Fatal(response, err)
	}
	replay, err := client.Control(ctx, "approve_blueprint", request)
	if err != nil || replay.Error != nil || !reflect.DeepEqual(response.Result, replay.Result) {
		t.Fatal("retry changed approval receipt", replay, err)
	}
	after, err := state.ReadRun(ctx, run.ID)
	if err != nil || after.PlanRevision != run.PlanRevision+1 || after.ID != run.ID || after.Status != domain.RunActive || after.WaitReason != "" {
		t.Fatal(after, err)
	}
	calls, err := state.ReadBudget(ctx, run.ID)
	if err != nil || calls != before {
		t.Fatal("control changed accumulated budget", calls, err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 3 || wakes.Load() != 2 {
		t.Fatal("read or approval created AI work", len(attempts), wakes.Load(), err)
	}
	request.Development = nil
	response, err = client.Control(ctx, "blueprint_review", request)
	if err != nil || response.Error == nil || response.Error.Code != "conflict" {
		t.Fatal("old planning target still offered", response, err)
	}
}

func TestDevelopmentApprovalWaitHonorsPolicyAndCancellation(t *testing.T) {
	ctx := context.Background()
	state, initial, run, fs, gate := acceptedDevelopmentPlanning(t)
	service := testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "within_scope"}))
	if _, err := service.AwaitDevelopmentApproval(ctx, run.ID); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("delegated policy unexpectedly requires owner", err)
	}
	service = testService(state, kernel.WithEvidence(fs), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "owner"}))
	waiting, err := service.AwaitDevelopmentApproval(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := initial.Cancel(ctx, run.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	command := domain.DevelopmentCommand{CommandID: "cancelled-approval", ExpectedVersion: waiting.Version, GateBatchID: gate.ID, GateBatchVersion: gate.Version, Target: gate.Target}
	if _, err := service.ActivateDevelopment(ctx, run.ID, "owner", command); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled plan resumed", err)
	}
	if _, err := service.AwaitDevelopmentApproval(ctx, run.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancel lost to wait", err)
	}
	if _, err := service.ReadDevelopmentReview(ctx, run.ID, "owner"); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled plan offered", err)
	}
}

type interruptedDevelopmentEvidence struct {
	ports.EvidenceStore
	beforeRead func()
}

func (e *interruptedDevelopmentEvidence) Read(ctx context.Context, ref domain.ArtifactRef) ([]byte, error) {
	if e.beforeRead != nil {
		call := e.beforeRead
		e.beforeRead = nil
		call()
	}
	return e.EvidenceStore.Read(ctx, ref)
}

func TestDevelopmentReviewDoesNotOfferCancelledPlanAfterEvidenceRead(t *testing.T) {
	ctx := context.Background()
	state, initial, run, fs, _ := acceptedDevelopmentPlanning(t)
	evidence := &interruptedDevelopmentEvidence{EvidenceStore: fs, beforeRead: func() {
		if err := initial.Cancel(ctx, run.ID, "owner"); err != nil {
			t.Fatal(err)
		}
	}}
	service := testService(state, kernel.WithEvidence(evidence), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "owner"}))
	if _, err := service.ReadDevelopmentReview(ctx, run.ID, "owner"); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cancelled plan offered", err)
	}
	current, err := state.ReadRun(ctx, run.ID)
	if err != nil || current.Status != domain.RunStopping || current.PlanRevision != run.PlanRevision {
		t.Fatal("read changed cancelled run", current, err)
	}
}

func TestDevelopmentReviewRejectsMissingEvidenceAndForeignIdentity(t *testing.T) {
	ctx := context.Background()
	state, _, run, fs, gate := acceptedDevelopmentPlanning(t)
	service := testService(state, kernel.WithEvidence(missingDevelopmentEvidence{fs, gate.PlanningContext.Body.ID}), kernel.WithDevelopmentPlanner(developmentPlanner{fs: fs, t: t, mode: "owner"}))
	for _, actor := range []string{"", "intruder"} {
		if _, err := service.ReadDevelopmentReview(ctx, run.ID, actor); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("foreign review disclosed evidence", actor, err)
		}
	}
	if _, err := service.ReadDevelopmentReview(ctx, run.ID, "owner"); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("unavailable public plan offered for approval", err)
	}
}
