package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
)

type WorkerInput struct {
	ReviewerIndex int
	Input         domain.ArtifactRef
	Binding       domain.ExecutionBinding
	ProjectID     string
}

// ReadWorkerInput returns only the current immutable input. BeginStart already issued
// the token: allow reads during starting while the spawn observation is recorded.
func (s *Service) ReadWorkerInput(ctx context.Context, token string) (WorkerInput, error) {
	return s.RecheckWorkerInput(ctx, token, nil)
}
func (s *Service) RecheckWorkerInput(ctx context.Context, token string, delivery *domain.Delivery) (WorkerInput, error) {
	var result WorkerInput
	if token == "" || len(token) > 512 {
		return result, domain.ErrUnauthorized
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		attempt, err := tx.FindAttemptByTokenHash(ctx, tokenHash(token))
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		x, err := readExecution(ctx, tx, attempt.ID)
		if err != nil {
			return err
		}
		if !x.current() || x.run.Status != domain.RunActive || x.run.CancelRequested || x.attempt.TokenRevoked || (x.attempt.Status != domain.AttemptStarting && x.attempt.Status != domain.AttemptRunning) || x.attempt.Deadline <= s.now().UTC().UnixMilli() {
			return domain.ErrConflict
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		plan, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
		if err != nil {
			return err
		}
		result.Input, err = tx.ReadArtifact(ctx, x.attempt.InputRef)
		if err != nil {
			return err
		}
		result.ProjectID = x.run.Request.ProjectID
		result.ReviewerIndex = slices.Index(x.step.Spec.RequiredRoles, x.attempt.Role)
		a := x.attempt
		result.Binding = domain.ExecutionBinding{RunID: a.RunID, StepID: a.StepID, PlanRevision: a.PlanRevision, PlanHash: plan.Plan.ContractHash, WorkspaceID: a.WorkspaceID, Generation: a.Generation, Role: a.Role, Purpose: a.Purpose, BatchID: a.BatchID}
		if delivery != nil {
			return s.recordDelivery(ctx, tx, a, *delivery)
		}
		return nil
	})
	return result, err
}
