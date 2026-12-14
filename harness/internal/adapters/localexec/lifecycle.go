package localexec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (e *Executor) processHandle(ctx context.Context, id domain.ExecutionIdentity) (process.Handle, error) {
	if _, err := e.record(id); err != nil {
		return process.Handle{}, err
	}
	h, err := e.process.Lookup(ctx, id.OperationKey)
	if err != nil {
		return h, err
	}
	if id.Handle.StartIdentity != "" {
		if id.Handle.Adapter != "local" {
			return h, domain.ErrConflict
		}
		hint := process.Handle{ID: operationID(id.OperationKey), PID: id.Handle.PID, GroupID: id.Handle.GroupID, StartIdentity: id.Handle.StartIdentity}
		if h != hint {
			return e.process.RecoverIdentity(ctx, id.OperationKey, hint)
		}
	}
	return h, nil
}
func observation(o process.Observation, h process.Handle) domain.Observation {
	return domain.Observation{State: o.State, NotStartedConfirmed: o.NotStartedConfirmed, Handle: handle(h)}
}
func (e *Executor) Observe(ctx context.Context, id domain.ExecutionIdentity) (domain.Observation, error) {
	h, err := e.processHandle(ctx, id)
	if err != nil {
		return domain.Observation{State: "unknown"}, err
	}
	o, err := e.process.Observe(ctx, h)
	return observation(o, h), err
}
func (e *Executor) Stop(ctx context.Context, id domain.ExecutionIdentity, _ string) (domain.Observation, error) {
	h, err := e.processHandle(ctx, id)
	if err != nil {
		return domain.Observation{State: "unknown"}, err
	}
	o, err := e.process.Stop(ctx, h, 100*time.Millisecond)
	return observation(o, h), err
}
func (e *Executor) Collect(ctx context.Context, id domain.ExecutionIdentity) (domain.ExecutionCollection, error) {
	if id.NotStartedConfirmed {
		return e.unstarted(ctx, id)
	}
	var result domain.ExecutionCollection
	h, err := e.processHandle(ctx, id)
	if err != nil {
		return result, err
	}
	out, err := e.process.Collect(ctx, h)
	if err != nil {
		return result, err
	}
	record, err := e.record(id)
	if err != nil {
		return result, err
	}
	if record.Resource != nil {
		if e.source == nil || record.Before == nil {
			return result, domain.ErrConflict
		}
		after, err := e.source.Inspect(ctx, *record.Resource)
		if err != nil {
			return result, err
		}
		result.Dirty = after.Dirty || (!record.Mutable && len(after.Ignored) > 0) || (!record.Mutable && after.OID != record.Before.OID)
	}
	report, err := e.readFile(operationID(id.OperationKey) + "/report.json")
	reason := ""
	if errors.Is(err, os.ErrNotExist) {
		reason = "missing_report"
	} else if err != nil {
		return result, err
	}
	if out.Truncated || out.TimedOut || !out.ExitKnown || out.ExitCode != 0 {
		reason = "incomplete_execution"
	}
	if record.Delivery == "mcp-v1" && len(report) > 0 {
		if !validAck(report) {
			reason = "invalid_ack"
			report = nil
		}
	}
	if reason != "" {
		report, err = json.Marshal(struct {
			SchemaVersion string `json:"schema_version"`
			Reason        string `json:"reason"`
			Report        []byte `json:"report"`
		}{"execution-error-v1", reason, report})
		if err != nil {
			return result, err
		}
	}
	result.Usage = observeUsage(out)
	if e.config.UsagePath != "" {
		e.recordAttemptUsage(ctx, record, out, result.Usage)
	}
	result.Output, err = e.save(ctx, report)
	if err != nil {
		return result, err
	}
	observedModel, observedEffort := observeConditions(out, e.config.ObservedConditionsV1)
	transcript, err := json.Marshal(domain.ExecutionTranscript{PreparedAt: record.PreparedAt, CollectedAt: time.Now().UnixMilli(), CLI: record.CLI, Stdin: record.Stdin, Output: result.Output, Usage: result.Usage, SchemaVersion: "v2", OperationKey: record.OperationKey, Input: record.Input, Requested: record.Requested, EffectiveModel: observedModel, EffectiveEffort: observedEffort, Stdout: out.Stdout, Stderr: out.Stderr, ExitKnown: out.ExitKnown, ExitCode: out.ExitCode, Truncated: out.Truncated, TimedOut: out.TimedOut})
	if err != nil {
		return result, err
	}
	result.Transcript, err = e.save(ctx, transcript)
	if err != nil {
		return result, err
	}
	result.CleanupComplete = true
	result.ExitCode = domain.KnownInt64{Known: out.ExitKnown, Value: int64(out.ExitCode)}
	return result, nil
}
func (e *Executor) unstarted(ctx context.Context, id domain.ExecutionIdentity) (domain.ExecutionCollection, error) {
	var result domain.ExecutionCollection
	if !validIdentity(id) || id.Handle.PID != 0 || id.Handle.StartIdentity != "" {
		return result, domain.ErrConflict
	}
	h, err := e.process.Lookup(ctx, id.OperationKey)
	if err == nil {
		o, observeErr := e.process.Observe(ctx, h)
		if observeErr != nil || !o.NotStartedConfirmed {
			return result, errors.Join(domain.ErrConflict, observeErr)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	raw, err := domain.EncodeStrict(struct {
		SchemaVersion string           `json:"schema_version"`
		AttemptID     domain.AttemptID `json:"attempt_id"`
		NotStarted    bool             `json:"not_started"`
	}{"execution-error-v1", id.AttemptID, true})
	if err != nil {
		return result, err
	}
	result.Output, err = e.save(ctx, raw)
	result.Transcript = result.Output
	result.CleanupComplete = err == nil
	return result, err
}
func (e *Executor) save(ctx context.Context, raw []byte) (domain.ArtifactRef, error) {
	stage, err := e.evidence.Stage(ctx, bytes.NewReader(raw), 4<<20)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return e.evidence.Finalize(ctx, stage)
}

// RecoverSubmitted requires explicit kernel authorization after receipt lookup.
func (e *Executor) RecoverSubmitted(ctx context.Context, id domain.ExecutionIdentity, input string) error {
	r, err := e.record(id)
	if err != nil || r.Input.ID != input || !r.Requested.RequireMCP {
		return domain.ErrConflict
	}
	h, err := e.processHandle(ctx, id)
	if err != nil {
		return err
	}
	sealer, ok := e.process.(interface {
		SealInterrupted(context.Context, string, process.Handle) error
	})
	if !ok {
		return domain.ErrUnsupported
	}
	return sealer.SealInterrupted(ctx, id.OperationKey, h)
}

func validAck(report []byte) bool {
	var ack struct {
		Status  string  `json:"status"`
		Receipt *string `json:"receipt_id"`
		Reason  *string `json:"reason"`
	}
	if len(report) > 2048 || domain.DecodeStrict(report, &ack) != nil {
		return false
	}
	if ack.Status == "submitted" {
		return ack.Receipt != nil && *ack.Receipt != "" && len(*ack.Receipt) <= 256 && ack.Reason == nil
	}
	return ack.Status == "submission_failed" && ack.Reason != nil && *ack.Reason != "" && len(*ack.Reason) <= 128 && ack.Receipt == nil
}
