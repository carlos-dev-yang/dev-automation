package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (d *ExecutionDriver) startRequest(ctx context.Context, claim domain.Claim) (domain.StartRequest, error) {
	a := claim.Attempt
	r := domain.StartRequest{OperationKey: "attempt:" + string(a.ID), AttemptID: a.ID, RunID: a.RunID, Role: a.Role, Purpose: a.Purpose, Token: claim.Token, InputRef: a.InputRef, SessionPolicy: "fresh", Deadline: a.Deadline, Mutable: a.Mutable,
		Binding: domain.ExecutionBinding{RunID: a.RunID, StepID: a.StepID, PlanRevision: a.PlanRevision, PlanHash: claim.Plan.ContractHash, WorkspaceID: a.WorkspaceID, Generation: a.Generation, Role: a.Role, Purpose: a.Purpose, BatchID: a.BatchID}}
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, a.ID)
		if err != nil {
			return err
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.attempt.Status != domain.AttemptStarting || x.attempt.TokenRevoked {
			return domain.ErrConflict
		}
		if err := checkLease(ctx, tx, a); err != nil {
			return err
		}
		r.Input, err = tx.ReadArtifact(ctx, a.InputRef)
		if err != nil {
			return err
		}
		if a.WorkspaceID != "" {
			w, err := tx.ReadWorkspace(ctx, a.WorkspaceID)
			if err != nil {
				return err
			}
			resource, err := executionSource(ctx, tx, x.run, w, claim.Plan)
			if err != nil {
				return err
			}
			r.Resource, r.CWD = &resource, w.Path
		}
		return nil
	})
	return r, err
}
