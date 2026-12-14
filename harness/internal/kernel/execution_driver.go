package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"time"
)

type ExecutionDriver struct {
	service           *Service
	executor          ports.AgentExecutor
	managementTimeout time.Duration
}

func NewExecutionDriver(service *Service, executor ports.AgentExecutor) *ExecutionDriver {
	return &ExecutionDriver{service: service, executor: executor, managementTimeout: 5 * time.Second}
}
func (d *ExecutionDriver) StartEffect(ctx context.Context, id domain.EffectID) error {
	return d.startEffect(ctx, id, nil)
}
func (d *ExecutionDriver) startEffect(ctx context.Context, id domain.EffectID, supported func(string) bool) error {
	claim, err := d.service.beginStart(ctx, id, supported)
	if err != nil {
		return err
	}
	request, err := d.startRequest(ctx, claim)
	if err == nil {
		err = d.registerRuntime(ctx, id, &request)
	}
	if err != nil {
		record, cancel := d.managementContext(ctx)
		defer cancel()
		return errors.Join(err, d.service.RecordStart(record, id, domain.StartObservation{Outcome: "not_started"}))
	}
	startCtx, cancel := context.WithDeadline(ctx, time.UnixMilli(request.Deadline))
	defer cancel()
	var observation domain.StartObservation
	var startErr error
	if startCtx.Err() != nil {
		observation.Outcome = "not_started"
	} else {
		observation, startErr = d.executor.Start(startCtx, request)
	}
	if observation.Outcome == "" {
		observation.Outcome = "unknown"
	}
	// The effect may have started even when Start returns an error or request context expires.
	management, cancelManagement := d.managementContext(ctx)
	defer cancelManagement()
	return errors.Join(startErr, d.service.RecordStart(management, id, observation))
}
func (d *ExecutionDriver) ReconcileRun(ctx context.Context, id domain.RunID, recovering bool) error {
	attempts, err := d.service.store.Attempts(ctx, id)
	if err != nil {
		return err
	}
	var failures []error
	for _, attempt := range attempts {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if recovering {
			if err := d.service.RecoverManagement(ctx, attempt); err != nil {
				failures = append(failures, err)
				continue
			}
		}
		if attempt.Status == domain.AttemptExited || attempt.Status == domain.AttemptFailed || attempt.Status == domain.AttemptCancelled {
			if attempt.Status == domain.AttemptExited && attempt.BatchID != "" {
				if err := d.service.RecoverEvaluationOutput(ctx, attempt.ID); err != nil {
					failures = append(failures, err)
				}
			}
			continue
		}
		management, cancel := d.managementContext(ctx)
		err := d.reconcileAttempt(management, attempt, recovering)
		cancel()
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
func (d *ExecutionDriver) reconcileAttempt(ctx context.Context, a domain.Attempt, recovering bool) error {
	run, err := d.service.store.ReadRun(ctx, a.RunID)
	if err != nil {
		return err
	}
	identity := domain.ExecutionIdentity{AttemptID: a.ID, OperationKey: "attempt:" + string(a.ID), Handle: a.Handle, NotStartedConfirmed: a.StartOutcome == "not_started"}
	if a.Status == domain.AttemptAllocated {
		if !run.CancelRequested {
			return nil
		}
		if err := d.service.CancelAllocation(ctx, a.ID); err != nil {
			return err
		}
		identity.NotStartedConfirmed = true
		return d.collect(ctx, a, identity)
	}
	if a.Status == domain.AttemptCollecting {
		return d.collect(ctx, a, identity)
	}
	observation, observeErr := d.executor.Observe(ctx, identity)
	if observeErr != nil || observation.State == "" {
		observation.State = "unknown"
	}
	if a.Status == domain.AttemptStarting {
		if err := d.recoverStarting(ctx, a, observation); err != nil {
			return err
		}
		if observation.Handle.StartIdentity != "" {
			identity.Handle = observation.Handle
		}
		identity.NotStartedConfirmed = observation.State == "absent_confirmed" && observation.NotStartedConfirmed
	}
	switch observation.State {
	case "unknown":
		return errors.Join(observeErr, d.service.RecordUnknown(ctx, a.ID))
	case "running":
		reason := d.stopReason(ctx, run, a, recovering)
		if reason == "" {
			return nil
		}

		confirmed, err := d.stopOwned(ctx, a, identity, reason)
		if err != nil || !confirmed {
			return err
		}
	case "exited", "absent_confirmed":
	default:
		return domain.ErrInvalidRequest
	}
	if err := d.service.RecordStopped(ctx, a.ID); err != nil {
		return err
	}
	return d.collect(ctx, a, identity)
}
func (d *ExecutionDriver) recoverStarting(ctx context.Context, a domain.Attempt, observed domain.Observation) error {
	var effect domain.Effect
	if err := d.service.store.Transact(ctx, func(tx ports.StateTx) error { var err error; effect, err = tx.FindStartEffect(ctx, a.ID); return err }); err != nil {
		return err
	}
	start := domain.StartObservation{Outcome: "unknown", Handle: observed.Handle}
	if observed.State == "absent_confirmed" && observed.NotStartedConfirmed {
		start.Outcome = "not_started"
	}
	if observed.Handle.StartIdentity != "" && (observed.State == "running" || observed.State == "exited") {
		start.Outcome = "started"
	}
	return d.service.RecordStart(ctx, effect.ID, start)
}
func (d *ExecutionDriver) collect(ctx context.Context, a domain.Attempt, identity domain.ExecutionIdentity) (outErr error) {
	effect, err := d.service.BeginManagement(ctx, a.ID, "collect_attempt")
	if err != nil {
		return err
	}
	defer func() {
		recordCtx, cancel := d.managementContext(ctx)
		defer cancel()
		outErr = errors.Join(outErr, d.service.EndManagement(recordCtx, effect.ID, outErr == nil))
	}()
	collection, err := d.collectOutput(ctx, a, identity)
	recordCtx, cancel := d.managementContext(ctx)
	defer cancel()
	ctx = recordCtx
	if err != nil {
		return errors.Join(err, d.service.BlockCollection(ctx, a.ID, "evidence_unavailable"))
	}
	d.service.observeCall(a, "parsed", "")
	result, err := d.collectedResult(ctx, a, collection)
	if err != nil {
		return errors.Join(err, d.service.BlockCollection(ctx, a.ID, "evidence_unavailable"))
	}
	if err := d.service.RecordCollected(ctx, a.ID, result); err != nil {
		return err
	}

	if !collection.CleanupComplete {
		return domain.ErrConflict
	}

	return nil
}

func (d *ExecutionDriver) stopOwned(ctx context.Context, a domain.Attempt, identity domain.ExecutionIdentity, reason string) (bool, error) {
	effect, err := d.service.BeginManagement(ctx, a.ID, "stop_attempt")
	if err != nil {
		return false, err
	}
	d.service.observeCall(a, "stop_requested", reason)
	stopped, err := d.executor.Stop(ctx, identity, reason)
	recordCtx, cancel := d.managementContext(ctx)
	defer cancel()
	ctx = recordCtx
	success := err == nil && (stopped.State == "exited" || stopped.State == "absent_confirmed")
	if recordErr := d.service.EndManagement(ctx, effect.ID, success); recordErr != nil {
		return false, errors.Join(err, recordErr)
	}
	if !success {
		return false, errors.Join(err, d.service.RecordUnknown(ctx, a.ID))
	}
	return true, nil
}

func (d *ExecutionDriver) collectedResult(ctx context.Context, a domain.Attempt, collection domain.ExecutionCollection) (domain.CollectedResult, error) {
	result := domain.CollectedResult{RawOutputRef: collection.Output.ID, Usage: collection.Usage, OutputRef: collection.Output.ID, TranscriptRef: collection.Transcript.ID, CleanupComplete: collection.CleanupComplete, Dirty: collection.Dirty, ExitCode: collection.ExitCode}
	if err := d.service.RegisterEvidence(ctx, collection.Output); err != nil {
		return result, err
	}
	if collection.Transcript.ID != "" {
		if err := d.service.RegisterEvidence(ctx, collection.Transcript); err != nil {
			return result, err
		}
	}
	resolved, err := d.service.resolveCollectedSubmission(ctx, a.ID, result)
	if err != nil {
		return result, err
	}
	if resolved.OutputRef != result.OutputRef {
		return resolved, nil
	}
	if a.BatchID == "" {
		raw, err := d.service.evidence.Read(ctx, collection.Output)
		if err != nil {
			return result, err
		}
		report, err := domain.ParseWorkerReport(raw)
		// Invalid/missing reports remain durable outputs, not completed/PASS assertions.
		// Candidate capture decides whether bounded finalization is possible.
		if err == nil {
			submission, err := report.Submission(collection.Output.ID)
			if err != nil {
				return result, err
			}
			submission.Dirty = collection.Dirty
			result.ObservedSubmission = &submission
		}
	}
	return result, nil
}

// DrainRun is called after dispatch has joined. It preserves Run intent and does
// not issue claims. Its outer deadline also bounds detached recording contexts.
func (d *ExecutionDriver) DrainRun(ctx context.Context, id domain.RunID) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		return domain.ErrInvalidRequest
	}
	return d.ReconcileRun(context.WithValue(ctx, drainDeadlineKey{}, deadline), id, true)
}

type drainDeadlineKey struct{}

func (d *ExecutionDriver) managementContext(ctx context.Context) (context.Context, context.CancelFunc) {
	deadline := time.Now().Add(d.managementTimeout)
	if bound, ok := ctx.Value(drainDeadlineKey{}).(time.Time); ok && bound.Before(deadline) {
		deadline = bound
	}
	return context.WithDeadline(lifecycle.Detach(ctx), deadline)
}

// Submission revokes authority immediately. Cancellation, recovery and the
// original deadline take priority over collecting provider usage.
func (d *ExecutionDriver) awaitUsage(ctx context.Context, a domain.Attempt) bool {
	var p managedProof
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		p, err = readManagedProof(ctx, tx, a)
		return err
	})
	return err == nil && d.withinUsageWindow(a, p, d.service.now().UnixMilli())
}

func (d *ExecutionDriver) withinUsageWindow(a domain.Attempt, p managedProof, now int64) bool {
	// A managed CLI may still be flushing its final JSONL total. Never
	// extend a shared writer or renew a revoked attempt token.
	window := d.managementTimeout
	if !a.Mutable && a.BatchID != "" && a.Purpose == "evaluate" {
		if a.Deadline-now <= d.managementTimeout.Milliseconds() {
			return false
		}
		window = 120 * time.Second
	}
	if policy, ok := d.executor.(interface{ UsageDrain(bool) time.Duration }); ok && a.Purpose != "evaluate" {
		if drain := policy.UsageDrain(a.Mutable); drain > 0 {
			// Leave time to stop and collect before the child process timeout.
			if a.Deadline-now <= d.managementTimeout.Milliseconds() {
				return false
			}
			window = max(window, drain)
		}
	}
	age := now - p.submittedAt
	return a.TokenRevoked && p.submit && now < a.Deadline && age >= 0 && age < window.Milliseconds()
}

// A persisted authenticated receipt can survive loss of the CLI output writer.
// The adapter must still prove process exit. Partial output never supplies PASS.
func (d *ExecutionDriver) collectOutput(ctx context.Context, a domain.Attempt, id domain.ExecutionIdentity) (domain.ExecutionCollection, error) {
	c, err := d.executor.Collect(ctx, id)
	restorer, ok := d.executor.(interface {
		RecoverSubmitted(context.Context, domain.ExecutionIdentity, string) error
	})
	if !errors.Is(err, domain.ErrEvidenceUnavailable) || !ok || id.NotStartedConfirmed {
		return c, err
	}
	check := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, e := tx.ReadAttempt(ctx, a.ID)
		if e != nil {
			return e
		}
		if current.Status != domain.AttemptCollecting || !current.TokenRevoked || current.InputRef != a.InputRef || current.Handle != id.Handle {
			return domain.ErrConflict
		}
		p, e := readManagedProof(ctx, tx, current)
		if e != nil || !p.complete() {
			return domain.ErrEvidenceUnavailable
		}
		receipt, e := tx.SubmissionForAttempt(ctx, a.ID)
		if e != nil || receipt.AttemptID != a.ID || receipt.RunID != a.RunID {
			return domain.ErrConflict
		}
		_, e = tx.ReadArtifact(ctx, receipt.Submission.ReportRef)
		return e
	})
	if check != nil {
		return c, errors.Join(err, check)
	}
	if e := restorer.RecoverSubmitted(ctx, id, a.InputRef); e != nil {
		return c, errors.Join(err, e)
	}
	return d.executor.Collect(ctx, id)
}

func (d *ExecutionDriver) stopReason(ctx context.Context, run domain.Run, a domain.Attempt, recovering bool) string {
	_, draining := ctx.Value(drainDeadlineKey{}).(time.Time)
	if !run.CancelRequested && !draining && d.service.now().UnixMilli() < a.Deadline && ((!recovering && !a.TokenRevoked) || (a.TokenRevoked && !a.Mutable && d.awaitUsage(ctx, a)) || (!recovering && a.TokenRevoked && a.Mutable && d.awaitUsage(ctx, a))) {
		return ""
	}
	reason := "deadline"
	if recovering {
		reason = "restart_recovery"
	}
	if a.TokenRevoked {
		reason = "submission_window"
		if a.Deadline-d.service.now().UnixMilli() <= d.managementTimeout.Milliseconds() {
			reason = "deadline_reserve"
		}
	}
	if run.CancelRequested {
		reason = "cancelled"
	}
	if draining {
		reason = "shutdown"
	}
	return reason
}
