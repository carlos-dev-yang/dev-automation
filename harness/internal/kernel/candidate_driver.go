package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"time"
)

type CandidateDriver struct {
	service   *Service
	collector ports.CandidateCollector
}

func NewCandidateDriver(service *Service, collector ports.CandidateCollector) *CandidateDriver {
	return &CandidateDriver{service: service, collector: collector}
}

func (d *CandidateDriver) Capture(ctx context.Context, id domain.AttemptID) error {
	request, err := d.request(ctx, id)
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if request.PlanningContext != nil {
		if err := d.service.verifyCandidateEvidence(work, request.PlanningContext.Candidate); err != nil {
			return err
		}
	}
	if request.Progress != nil {
		if err := d.service.verifyCandidateEvidence(work, *request.Progress); err != nil {
			return err
		}
	}
	observation, err := d.collector.Capture(work, request)
	if err != nil {
		return err
	}
	// CaptureCandidate rechecks revision, current Attempt, cancellation and lease
	// after external I/O. No transaction or SQL lock spans Git/evidence work.
	return d.service.CaptureCandidate(ctx, id, observation)
}

func (d *CandidateDriver) request(ctx context.Context, id domain.AttemptID) (domain.CandidateCapture, error) {
	var r domain.CandidateCapture
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		x, err := readExecution(ctx, tx, id)
		if err != nil {
			return err
		}
		if !x.current() || x.run.CancelRequested || x.run.Status != domain.RunActive || x.step.Status != domain.StepSubmitting || x.attempt.Status != domain.AttemptExited || !x.attempt.CleanupComplete || x.attempt.BatchID != "" {
			return domain.ErrConflict
		}
		if err := checkLease(ctx, tx, x.attempt); err != nil {
			return err
		}
		plan, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
		if err != nil {
			return err
		}
		r.Run, r.Step, r.Attempt, r.Plan = x.run, x.step, x.attempt, plan.Plan
		r.Progress, err = acceptedProgress(ctx, tx, x.step, plan.Plan)
		if err != nil {
			return err
		}
		r.PlanningContext, err = planningContext(ctx, tx, domain.InputScope{Step: x.step, Plan: plan.Plan, Purpose: x.attempt.Purpose})
		if err != nil {
			return err
		}
		r.Input, err = tx.ReadArtifact(ctx, x.attempt.InputRef)
		if err != nil {
			return err
		}
		r.Report, err = tx.ReadArtifact(ctx, x.attempt.OutputRef)
		if err != nil {
			return err
		}
		if x.attempt.WorkspaceID != "" {
			w, err := tx.ReadWorkspace(ctx, x.attempt.WorkspaceID)
			if err != nil {
				return err
			}
			resource, err := executionSource(ctx, tx, x.run, w, plan.Plan)
			if err != nil {
				return err
			}
			r.Resource = &resource
		}
		return nil
	})
	return r, err
}
