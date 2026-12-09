package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// WaitForVerificationDecision is an internal coordinator action. Failed work
// uses its worker decision except dev-feature execution, which uses bounded
// revision recovery. A standalone gate retains a separate failed boundary
// without inventing a worker or granting an automatic retry.
func (s *Service) WaitForVerificationDecision(ctx context.Context, stepID domain.StepID) error {
	id, err := newID()
	if err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		step, err := tx.ReadStep(ctx, stepID)
		if err != nil {
			return err
		}
		plan, err := tx.ReadPlan(ctx, step.RunID, step.PlanRevision)
		if err != nil {
			return err
		}
		if usesRecoveryBoundary(step, plan.Plan) {
			return s.waitForRecoveryBoundary(ctx, tx, step, "decision")
		}
		x, err := readExecution(ctx, tx, step.CurrentAttemptID)
		if err != nil {
			return err
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || (step.Status != domain.StepRejected && step.Status != domain.StepErrored) {
			return domain.ErrConflict
		}
		b, err := tx.ReadBatch(ctx, step.CurrentBatchID)
		if err != nil {
			return err
		}
		if b.Status != "finished" || b.Result.Result == domain.Pass || b.RunID != x.run.ID || b.StepID != stepID || b.PlanRevision != x.run.PlanRevision || b.Generation != x.attempt.Generation || x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete {
			return domain.ErrConflict
		}
		if err := batchQuiescent(ctx, tx, b); err != nil {
			return err
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		decision := domain.Decision{VerificationBatchID: b.ID, ID: id, RunID: x.run.ID, StepID: step.ID, AttemptID: x.attempt.ID, PlanRevision: x.run.PlanRevision, Status: "open", ProgressRef: "batch:" + b.ID, Details: domain.DecisionDetails{Question: "검증을 통과하지 못했습니다. 기존 승인 범위 안에서 추가 교정할 범위를 지정해 주세요. 중단하려면 Run 취소를 사용하세요.", Options: []string{}, Impact: "기존 결과와 검증 증거를 보존합니다. 답변은 잔여 예산 내 새 작업을 허용하며 실패한 결과의 수락을 허용하지 않습니다."}}
		if err := s.insertDecision(ctx, tx, decision); err != nil {
			return err
		}
		if err := blockWorkspace(ctx, tx, x.attempt); err != nil {
			return err
		}
		if err := domain.CheckRunTransition(x.run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: "decision"}); err != nil {
			return err
		}
		x.run.Status = domain.RunWaiting
		x.run.WaitReason = "decision"
		if err := tx.CASRun(ctx, x.run, x.run.Version); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: x.run.ID, Kind: "verification.decision", EntityID: b.ID, Payload: id, CreatedAt: s.now().UTC().UnixMilli()})
	})
}

func usesRecoveryBoundary(step domain.Step, plan domain.Plan) bool {
	return step.Spec.Kind == domain.StepGate || developmentWork(step, plan) || (plan.Workflow == "dev-feature" && plan.Phase == "planning")
}
