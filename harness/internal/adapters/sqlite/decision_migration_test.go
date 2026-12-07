package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"path/filepath"
	"testing"
)

func TestDecisionMigrationUsesKernelEventNotWorkerProgressPrefix(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Transact(ctx, func(tx ports.StateTx) error {
		if err := tx.InsertRun(ctx, domain.Run{ID: "run", Status: domain.RunWaiting, Version: 1, PlanRevision: 1, Request: domain.IntakeRequest{Source: "test", ProjectID: "p", ExternalKey: "one"}}); err != nil {
			return err
		}
		if err := tx.InsertPlan(ctx, domain.PlanRecord{RunID: "run", Revision: 1}); err != nil {
			return err
		}
		if err := tx.InsertStep(ctx, domain.Step{ID: "step", RunID: "run", PlanRevision: 1, Version: 1, Status: domain.StepRejected, Spec: domain.StepSpec{Kind: domain.StepWork}}); err != nil {
			return err
		}
		if err := tx.InsertBatch(ctx, domain.EvaluationBatch{ID: "batch", RunID: "run", StepID: "step", Version: 1, Status: "finished"}); err != nil {
			return err
		}
		for _, id := range []string{"worker", "verification"} {
			if err := tx.InsertAttempt(ctx, domain.Attempt{ID: domain.AttemptID(id), RunID: "run", StepID: "step", PlanRevision: 1, Status: domain.AttemptExited, TokenHash: id}); err != nil {
				return err
			}
			if err := tx.InsertDecision(ctx, domain.Decision{ID: id, RunID: "run", StepID: "step", AttemptID: domain.AttemptID(id), PlanRevision: 1, Status: "open", ProgressRef: "batch:batch", Details: domain.DecisionDetails{Question: "Scope?", Options: []string{}, Impact: "Work remains retained"}}); err != nil {
				return err
			}
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: "run", Kind: "verification.decision", EntityID: "batch", Payload: "verification"})
	}); err != nil {
		t.Fatal(err)
	}
	// Restore the prior schema without making production adapters write old columns.
	if _, err := s.db.ExecContext(ctx, "ALTER TABLE decisions DROP COLUMN verification_batch_id; DELETE FROM schema_migrations WHERE version='018_decision_verification.sql'"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Transact(ctx, func(tx ports.StateTx) error {
		worker, err := tx.ReadDecision(ctx, "worker")
		if err != nil {
			return err
		}
		gate, err := tx.ReadDecision(ctx, "verification")
		if err != nil {
			return err
		}
		if worker.VerificationBatchID != "" || gate.VerificationBatchID != "batch" || worker.ProgressRef != gate.ProgressRef {
			t.Fatal(worker, gate)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
