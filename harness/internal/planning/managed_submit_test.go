package planning_test

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

type failSubmissionEvidence struct {
	ports.EvidenceStore
	fail     bool
	failRead bool
}

func (s *failSubmissionEvidence) Stage(ctx context.Context, r io.Reader, limit int64) (domain.StagedArtifact, error) {
	if s.fail {
		return domain.StagedArtifact{}, domain.ErrEvidenceUnavailable
	}
	return s.EvidenceStore.Stage(ctx, r, limit)
}

func (s *failSubmissionEvidence) Read(ctx context.Context, ref domain.ArtifactRef) ([]byte, error) {
	if s.failRead {
		return nil, domain.ErrEvidenceUnavailable
	}
	return s.EvidenceStore.Read(ctx, ref)
}

func TestManagedSubmitPersistsBeforeRevokeAndRetriesWithoutNewAuthority(t *testing.T) {
	compiler, evidence, run, _, evidenceRoot := fixtureWithTimeout(t, 10000)
	ctx := context.Background()
	state, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.InsertRun(ctx, run) }); err != nil {
		t.Fatal(err)
	}
	failing := &failSubmissionEvidence{EvidenceStore: evidence}
	clock := atomic.Int64{}
	clock.Store(time.Now().UnixMilli())
	service := kernel.New(state, kernel.WithExecutionInputs(compiler), kernel.WithEvidence(failing), kernel.WithClock(func() time.Time { return time.UnixMilli(clock.Load()) }))
	plan, err := compiler.Compile(ctx, run, workflow.Assessment{Intent: "inquiry", RequirementsClear: true}, "lean", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetPlan(ctx, run.ID, "owner", run.Version, plan); err != nil {
		t.Fatal(err)
	}
	ready, _ := state.FindActionCandidates(ctx, 10)
	if _, err := service.Claim(ctx, ready[0]); err != nil {
		t.Fatal(err)
	}
	effects, _ := state.PendingEffects(ctx, 10)
	start, err := service.BeginStart(ctx, effects[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	common := api.NewManaged(service, nil, api.WithManagedInputs(evidence))
	operator, err := protocol.OperatorAuth("owner", strings.Repeat("o", 32))
	if err != nil {
		t.Fatal(err)
	}
	auth, err := protocol.WorkerAuth(operator, service.AuthenticateWorkerToken)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(common, auth)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client, err := protocol.NewClient(server.URL, start.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	report := domain.WorkerReport{SchemaVersion: "v2", Intent: "completed", Summary: "answer ready", ProgressRef: "answer", Checks: []string{}, Risks: []string{}, EvidenceRefs: []string{}, Artifact: &domain.ArtifactDelivery{Format: "text", Content: "Persisted MCP answer"}}
	raw, err := domain.EncodeStrict(report)
	if err != nil {
		t.Fatal(err)
	}
	request := api.Request{SchemaVersion: "v2", CommandID: "submit-1", ProjectID: "p", Payload: raw}
	failing.fail = true
	if _, err := common.Invoke(ctx, "submit", request, api.Principal{AttemptToken: start.Token}); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("evidence failure accepted", err)
	}
	attempts, _ := state.Attempts(ctx, run.ID)
	if attempts[0].TokenRevoked {
		t.Fatal("failed save revoked worker")
	}
	pending, _ := state.PendingEffects(ctx, 10)
	for _, e := range pending {
		if e.Kind == "stop_attempt" {
			t.Fatal("failed save queued stop")
		}
	}
	failing.fail = false
	// The child may submit before the parent's spawn observation is committed.
	response, err := client.Invoke(ctx, "submit", request)
	if err != nil || response.Error != nil {
		t.Fatal("early submission", response, err)
	}
	again, err := client.Invoke(ctx, "submit", request)
	if err != nil || again.Error != nil {
		t.Fatal("lost receipt on retry", again, err)
	}
	if _, err := common.Invoke(ctx, "guide", api.Request{SchemaVersion: "v2"}, api.Principal{AttemptToken: start.Token}); err == nil {
		t.Fatal("submitted token still reads")
	}
	request.CommandID = "submit-2"
	if response, err := client.Invoke(ctx, "submit", request); err != nil || response.Error == nil {
		t.Fatal("revoked token made new submission", response, err)
	}
	request.CommandID = "submit-1"
	report.Summary = "changed"
	request.Payload, err = domain.EncodeStrict(report)
	if err != nil {
		t.Fatal(err)
	}
	if response, err := client.Invoke(ctx, "submit", request); err != nil || response.Error == nil {
		t.Fatal("changed payload reused receipt", response, err)
	}
	if err := service.RecordStart(ctx, effects[0].ID, domain.StartObservation{Outcome: "started", Handle: domain.ExecutionHandle{Adapter: "fixture", StartIdentity: "owned"}}); err != nil {
		t.Fatal(err)
	}
	if err := service.RecordStopped(ctx, start.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	rawOutput := save(t, evidence, map[string]string{"reason": "missing_report"})
	if err := service.RegisterEvidence(ctx, rawOutput); err != nil {
		t.Fatal(err)
	}
	driver := kernel.NewExecutionDriver(service, submittedCollection{output: rawOutput})
	failing.failRead = true
	if err := driver.ReconcileRun(ctx, run.ID, false); !errors.Is(err, domain.ErrEvidenceUnavailable) {
		t.Fatal("missing submission evidence did not block", err)
	}
	blocked, err := state.ReadRun(ctx, run.ID)
	if err != nil || blocked.Status != domain.RunWaiting || blocked.WaitReason != "evidence_unavailable" {
		t.Fatal(blocked, err)
	}
	failing.failRead = false
	clock.Add(1000) // Honor the durable retry backoff without wall-clock sleeping.
	if err := driver.ReconcileRun(ctx, run.ID, false); err != nil {
		t.Fatal(err)
	}
	attempts, err = state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 1 || attempts[0].OutputRef == rawOutput.ID || attempts[0].ExitCode.Value != 143 {
		t.Fatal("report not selected or real exit erased", attempts, err)
	}
	if err := kernel.NewCandidateDriver(service, candidate.New(evidence, nil, nil)).Capture(ctx, start.Attempt.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.AcceptInquiry(ctx, start.Step.ID); err != nil {
		t.Fatal(err)
	}
	accepted, err := state.ReadCandidate(ctx, start.Step.ID)
	if err != nil {
		t.Fatal(err)
	}
	body, err := evidence.Read(ctx, accepted.Report)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := domain.ParseWorkerReport(body)
	if err != nil || stored.Artifact.Content != "Persisted MCP answer" {
		t.Fatal(stored, err)
	}
	if err := evidence.Verify(ctx, rawOutput); err != nil {
		t.Fatal("raw collection lost", err)
	}
	// Model a migrated, collected local spawn whose start marker was uncertain.
	// It is not evidence of non-execution and cannot waive the raw output.
	savedAttempt := attempts[0]
	legacy := savedAttempt
	legacy.Handle.Adapter = "local"
	legacy.StartOutcome = "unknown"
	legacy.RawOutputRef = ""
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.WriteAttempt(ctx, legacy, domain.AttemptExited) }); err != nil {
		t.Fatal(err)
	}
	if _, err := service.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("unknown legacy spawn waived raw evidence")
	}
	if err := state.Transact(ctx, func(tx ports.StateTx) error { return tx.WriteAttempt(ctx, savedAttempt, domain.AttemptExited) }); err != nil {
		t.Fatal(err)
	}
	original, err := evidence.Read(ctx, rawOutput)
	if err != nil {
		t.Fatal(err)
	}
	object := filepath.Join(evidenceRoot, "objects", rawOutput.Hash)
	if err := os.WriteFile(object, []byte("corrupted raw output"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.FinishRun(ctx, run.ID); err == nil {
		t.Fatal("terminal accepted lost raw collection output")
	}
	if err := os.WriteFile(object, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.FinishRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}

	attempts, _ = state.Attempts(ctx, run.ID)
	if len(attempts) != 1 {
		t.Fatal("unnecessary finalizer", attempts)
	}
}

// Only collection is involved: process stop is already confirmed above. The
// real driver and SQLite must preserve this observed exit and missing CLI file.
type submittedCollection struct {
	ports.AgentExecutor
	output domain.ArtifactRef
}

func (s submittedCollection) Collect(context.Context, domain.ExecutionIdentity) (domain.ExecutionCollection, error) {
	return domain.ExecutionCollection{Output: s.output, CleanupComplete: true, ExitCode: domain.KnownInt64{Known: true, Value: 143}}, nil
}
