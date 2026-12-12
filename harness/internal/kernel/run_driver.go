package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// RunDrivers provides the existing lifecycle drivers used by the coordinator.
type RunDrivers struct {
	PRMerge    *PRMergeDriver
	Acceptance *AcceptanceDriver
	PRCreation *PRCreationDriver
	// Development is enabled only by a host assembling native plan checks and recovery.
	Development  bool
	Sync         *SyncDriver
	Integration  *LocalIntegrationDriver
	Planning     *PlanningDriver
	Verification *VerificationDriver
	Execution    *ExecutionDriver
	Candidate    *CandidateDriver
	Finalization *FinalizationDriver
	Workspace    *WorkspaceDriver
	StableView   *StableViewDriver
}

// RunDriver advances one durable action at a time through existing claim/effect services.
type RunDriver struct {
	service *Service
	drivers RunDrivers
}

func NewRunDriver(s *Service, drivers RunDrivers) *RunDriver {
	return &RunDriver{service: s, drivers: drivers}
}
func (d *RunDriver) Advance(ctx context.Context, id domain.RunID, recovering bool) (bool, error) {
	run, err := d.service.store.ReadRun(ctx, id)
	if err != nil {
		return false, err
	}
	if run.Status.Terminal() {
		return d.advanceTerminal(ctx, id, recovering)
	}
	if d.drivers.Execution == nil {
		return false, domain.ErrUnsupported
	}
	if err := d.drivers.Execution.ReconcileRun(ctx, id, recovering); err != nil {
		return false, err
	}
	run, err = d.service.store.ReadRun(ctx, id)
	if err != nil {
		return false, err
	}
	if handled, err := d.recoverChecks(ctx, run.ID); handled || err != nil {
		return false, err
	}
	if d.drivers.Verification != nil && d.drivers.Verification.checks != nil {
		if handled, err := d.drivers.Verification.checks.AdvanceAdvisory(ctx, run.ID, recovering); handled || err != nil {
			return false, err
		}
	}
	if run.Status == domain.RunActive {
		if err := d.requireSupportedPlan(ctx, run); err != nil {
			return false, err
		}
	}
	handled, err := d.effect(ctx, run)
	if err != nil || handled {
		return false, err
	}
	switch run.Status {
	case domain.RunStopping:
		return false, d.advanceStopping(ctx, run, recovering)
	case domain.RunWaiting:
		return false, d.advanceWaiting(ctx, run, recovering)
	case domain.RunPlanning:
		if d.drivers.Planning == nil {
			return false, domain.ErrUnsupported
		}
		return false, d.drivers.Planning.Advance(ctx, run.ID)
	case domain.RunActive:
		return false, d.advancePlan(ctx, run)
	default:
		return false, domain.ErrConflict
	}
}
func (d *RunDriver) effect(ctx context.Context, run domain.Run) (bool, error) {
	effects, err := d.service.store.RunEffects(ctx, run.ID)
	if err != nil {
		return false, err
	}
	for _, effect := range effects {
		if effect.Kind == "prepare_workspace" {
			if d.drivers.Workspace == nil {
				return false, domain.ErrUnsupported
			}
			if effect.State == "pending" {
				if run.CancelRequested {
					continue
				}
				return true, d.drivers.Workspace.PrepareEffect(ctx, effect.ID)
			}
			return true, d.drivers.Workspace.RecoverEffect(ctx, effect.ID)
		}
		if effect.Kind == "prepare_stable_view" {
			if d.drivers.StableView == nil {
				return false, domain.ErrUnsupported
			}
			if effect.State == "pending" {
				if run.CancelRequested {
					continue
				}
				return true, d.drivers.StableView.PrepareEffect(ctx, effect.ID)
			}
			return true, d.drivers.StableView.RecoverEffect(ctx, effect.ID)
		}
		if effect.Kind == "start_attempt" && effect.State == "pending" && !run.CancelRequested {
			return true, d.drivers.Execution.startEffect(ctx, effect.ID, d.assembledWorkflow)
		}
	}
	return false, nil
}
func (d *RunDriver) advancePlan(ctx context.Context, run domain.Run) error {
	var plan domain.PlanRecord
	var steps []domain.Step
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		plan, err = tx.ReadPlan(ctx, run.ID, run.PlanRevision)
		if err != nil {
			return err
		}
		steps, err = tx.ReadSteps(ctx, run.ID, run.PlanRevision)
		return err
	})
	if err != nil {
		return err
	}
	// Workflow admission reflects the assembled verification capability.
	if !d.assembledWorkflow(plan.Plan.Workflow) {
		return domain.ErrUnsupported
	}
	for _, step := range steps {
		switch step.Status {
		case domain.StepAccepted:
			continue
		case domain.StepPending:
			return d.service.AdvancePlan(ctx, run.ID)
		case domain.StepReady:
			err := d.beginStep(ctx, step)
			if reason := planningWaitReason(err); reason != "" {
				return d.service.suspendAllocation(ctx, run, step, reason, planningWaitCode(err), err)
			}
			return err
		case domain.StepSubmitting:
			return d.submit(ctx, step, plan.Plan.Workflow)
		case domain.StepVerifying:
			if d.drivers.Verification == nil {
				return domain.ErrUnsupported
			}
			err := d.drivers.Verification.Advance(ctx, step.CurrentBatchID)
			if reason := planningWaitReason(err); reason != "" {
				return d.service.suspendAllocation(ctx, run, step, reason, planningWaitCode(err), err)
			}
			return err
		case domain.StepRejected, domain.StepErrored:
			return d.failedStep(ctx, run, plan.Plan, step)
		case domain.StepRunning:
			return nil
		default:
			return domain.ErrUnsupported
		}
	}
	if plan.Plan.Workflow == "dev-feature" && plan.Plan.Phase == "planning" {
		return d.advanceDevelopmentPlan(ctx, run)
	}
	if remoteGoal(run.Request.Goal) {
		if _, err := d.service.FinishRun(ctx, run.ID); err == nil {
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) && !errors.Is(err, domain.ErrConflict) {
			return err
		}
		_, err := d.service.AwaitRemoteGoal(ctx, run.ID)
		return err
	}
	if run.Request.Goal == domain.GoalSynced {
		return d.finishSyncedPlan(ctx, run)
	}
	_, err = d.service.FinishRun(ctx, run.ID)
	return err
}
func (d *RunDriver) submit(ctx context.Context, step domain.Step, workflow string) error {
	current, err := d.service.store.ReadCandidate(ctx, step.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if errors.Is(err, domain.ErrNotFound) || current.AttemptID != step.CurrentAttemptID || current.PlanRevision != step.PlanRevision {
		if d.drivers.Candidate == nil {
			return domain.ErrUnsupported
		}
		return d.drivers.Candidate.Capture(ctx, step.CurrentAttemptID)
	}
	if workflow == "inquiry" {
		return d.service.AcceptInquiry(ctx, step.ID)
	}
	_, err = d.service.BeginVerification(ctx, step.ID)
	return err
}

func (d *RunDriver) requireSupportedPlan(ctx context.Context, run domain.Run) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		plan, err := tx.ReadPlan(ctx, run.ID, run.PlanRevision)
		if err != nil {
			return err
		}
		if !d.assembledWorkflow(plan.Plan.Workflow) {
			return domain.ErrUnsupported
		}
		return nil
	})
}

func (d *RunDriver) assembledWorkflow(name string) bool {
	if name == "dev-feature" {
		_, automatic := d.service.recovery.(ports.AutomaticRecoveryPlanner)
		return d.drivers.Development && d.drivers.Verification != nil && d.service.development != nil && automatic && d.service.recoveryInspector != nil
	}
	return name == "inquiry" || (d.drivers.Verification != nil && (name == "quick-code" || name == "quick-document"))
}

func (d *RunDriver) recoverChecks(ctx context.Context, id domain.RunID) (bool, error) {
	effects, err := d.service.store.RunEffects(ctx, id)
	if err != nil {
		return false, err
	}
	for _, effect := range effects {
		if effect.Kind != "run_check" || effect.State != "executing" {
			continue
		}
		if d.drivers.Verification == nil || d.drivers.Verification.checks == nil {
			return false, domain.ErrUnsupported
		}
		var recovery checkRecovery
		if err := domain.DecodeStrict([]byte(effect.Payload), &recovery); err != nil {
			return false, err
		}
		return true, d.drivers.Verification.checks.Recover(ctx, recovery.BatchID, recovery.CheckID)
	}
	return false, nil
}

func (d *RunDriver) advanceTerminal(ctx context.Context, id domain.RunID, recovering bool) (bool, error) {
	if d.drivers.PRMerge != nil {
		if recovering {
			if err := d.drivers.PRMerge.Advance(ctx, id, true); err != nil {
				return false, err
			}
		}
		if err := d.drivers.PRMerge.Advance(ctx, id, false); err != nil {
			return false, err
		}
	}

	if d.drivers.Acceptance != nil {
		if recovering {
			if err := d.drivers.Acceptance.Advance(ctx, id, true); err != nil {
				return false, err
			}
		}
		if err := d.drivers.Acceptance.Advance(ctx, id, false); err != nil {
			return false, err
		}
	}

	if d.drivers.PRCreation != nil {
		if recovering {
			if err := d.drivers.PRCreation.Advance(ctx, id, true); err != nil {
				return false, err
			}
		}
		if err := d.drivers.PRCreation.Advance(ctx, id, false); err != nil {
			return false, err
		}
	}

	if d.drivers.Sync != nil {
		if recovering {
			if err := d.drivers.Sync.Advance(ctx, id, true); err != nil {
				return false, err
			}
		}
		if err := d.drivers.Sync.Advance(ctx, id, false); err != nil {
			return false, err
		}
	}
	if d.drivers.Integration != nil {
		if recovering {
			if err := d.drivers.Integration.Advance(ctx, id, true); err != nil {
				return false, err
			}
		}
		if err := d.drivers.Integration.Advance(ctx, id, false); err != nil {
			return false, err
		}
	}
	if d.drivers.Finalization == nil {
		return false, domain.ErrUnsupported
	}
	if recovering {
		if err := d.drivers.Finalization.Recover(ctx, id); err != nil {
			return false, err
		}
	}
	result, err := d.drivers.Finalization.Advance(ctx, id)
	if result.Status != "complete" || err != nil {
		return false, err
	}
	return d.terminalManagementSettled(ctx, id)
}
func (d *RunDriver) terminalManagementSettled(ctx context.Context, id domain.RunID) (bool, error) {
	var checks []func(context.Context, domain.RunID) (bool, error)
	if d.drivers.PRMerge != nil {
		checks = append(checks, d.drivers.PRMerge.settled)
	}
	if d.drivers.Acceptance != nil {
		checks = append(checks, d.drivers.Acceptance.settled)
	}
	if d.drivers.Integration != nil {
		checks = append(checks, d.drivers.Integration.settled)
	}
	if d.drivers.PRCreation != nil {
		checks = append(checks, d.drivers.PRCreation.settled)
	}
	if d.drivers.Sync != nil {
		checks = append(checks, d.drivers.Sync.settled)
	}
	for _, check := range checks {
		settled, err := check(ctx, id)
		if err != nil || !settled {
			return false, err
		}
	}
	return true, nil
}

func (d *RunDriver) advanceStopping(ctx context.Context, run domain.Run, recovering bool) error {
	if remoteGoal(run.Request.Goal) {
		return d.advanceRemoteWait(ctx, run, recovering)
	}
	if run.Request.Goal == domain.GoalSynced && d.drivers.Sync != nil {
		if err := d.drivers.Sync.Advance(ctx, run.ID, recovering); err != nil {
			return err
		}
		settled, err := d.drivers.Sync.settled(ctx, run.ID)
		if err != nil || !settled {
			return err
		}
	}
	_, err := d.service.FinishRun(ctx, run.ID)
	return err
}

func (d *RunDriver) retryPlanningBoundary(ctx context.Context, run domain.Run, step domain.Step) error {
	if err := d.service.WaitForVerificationDecision(ctx, step.ID); err != nil {
		return err
	}
	current, err := d.service.store.ReadRun(ctx, run.ID)
	if err != nil {
		return err
	}
	_, err = d.service.RetryPlanning(ctx, run.ID, "", domain.PlanningRetryCommand{CommandID: "auto:" + step.CurrentBatchID, ExpectedVersion: current.Version, StepID: step.ID, Reason: "bounded correction of failed planning contract"})
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "planning.retry_blocked", EntityID: step.CurrentBatchID, Payload: preparationBlockCode(err), CreatedAt: d.service.now().UnixMilli()})
	})
}

func (d *RunDriver) advanceWaiting(ctx context.Context, run domain.Run, recovering bool) error {
	if remoteGoal(run.Request.Goal) && run.WaitReason == "remote_integration" {
		return d.advanceRemoteWait(ctx, run, recovering)
	}
	if run.Request.Goal == domain.GoalSynced && (run.WaitReason == "sync_approval" || run.WaitReason == "sync_failed") {
		return d.advanceSyncWait(ctx, run, recovering)
	}
	if run.WaitReason == "recovery" {
		if !d.assembledWorkflow("dev-feature") {
			return domain.ErrUnsupported
		}
		return d.service.AdvanceDevelopmentRecovery(ctx, run.ID)
	}
	return nil
}

func (d *RunDriver) failedStep(ctx context.Context, run domain.Run, plan domain.Plan, step domain.Step) error {
	if plan.Workflow == "dev-feature" && plan.Phase == "planning" {
		return d.retryPlanningBoundary(ctx, run, step)
	}
	if plan.Workflow == "dev-feature" && plan.Phase == "execution" {
		return d.service.QueueDevelopmentRecovery(ctx, step.ID)
	}
	if plan.Workflow == "quick-code" && step.Status == domain.StepRejected {
		if queued, err := d.service.queueQuickRepair(ctx, step); queued || err != nil {
			return err
		}
	}
	return d.service.WaitForVerificationDecision(ctx, step.ID)
}
