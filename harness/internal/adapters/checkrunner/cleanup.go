package checkrunner

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const checkEvidenceMaxBytes = 4 << 20

// Bytes remain base64, preserving non-UTF8 check logs without silent truncation.
type checkEvidence struct {
	Advisory       bool                      `json:"advisory,omitempty"`
	ObservedSource *domain.TargetObservation `json:"observed_source,omitempty"`
	SchemaVersion  string                    `json:"schema_version"`
	OperationKey   string                    `json:"operation_key"`
	Handle         process.Handle            `json:"handle"`
	CheckID        string                    `json:"check_id"`
	Reason         string                    `json:"reason"`
	Stdout         []byte                    `json:"stdout"`
	Stderr         []byte                    `json:"stderr"`
	ExitKnown      bool                      `json:"exit_known"`
	ExitCode       int                       `json:"exit_code"`
	Truncated      bool                      `json:"truncated"`
	TimedOut       bool                      `json:"timed_out"`
}

func (r *Runner) DescribeCheckCapture(req domain.CheckExecution) (domain.CheckCapture, error) {
	spec := domain.CheckCapture{AdvisoryID: req.AdvisoryID, BatchID: req.BatchID, CheckID: req.Spec.ID, OperationKey: req.OperationKey}
	if !spec.Valid() {
		return spec, domain.ErrInvalidRequest
	}
	return spec, nil
}
func unstartedReason(reason string) bool {
	return reason == "not_started" || reason == "unsupported_command" || reason == "source_not_candidate" || reason == "recovered_capture_absent"
}

func (r *Runner) cleanupEvidence(ctx context.Context, req domain.RuntimeCleanup) (checkEvidence, error) {
	var evidence checkEvidence
	x := req.Resource
	if x.Kind != "check_capture" || x.Check == nil || !x.Check.Valid() || x.State != "retiring" || x.Ownership != "exclusive" || x.CleanupPhase != "post_run" || x.OwnerRunID == "" || x.ID != "check:"+x.Check.OperationKey || string(x.EffectID) != x.Check.OperationKey || req.Check == nil || req.Check.ID != x.Check.CheckID || req.Output != req.Check.Output {
		return evidence, domain.ErrConflict
	}
	raw, err := r.store.Read(ctx, req.Output)
	if err != nil {
		return evidence, err
	}
	if err := domain.DecodeStrictBounded(raw, &evidence, checkEvidenceMaxBytes); err != nil {
		return evidence, err
	}
	if evidence.SchemaVersion != "v2" || evidence.OperationKey != x.Check.OperationKey || evidence.CheckID != x.Check.CheckID {
		return evidence, domain.ErrConflict
	}
	if evidence.Advisory != req.Check.Advisory || evidence.Advisory != (x.Check.AdvisoryID != "") {
		return evidence, domain.ErrConflict
	}
	if evidence.Handle.ID == "" {
		if !unstartedReason(evidence.Reason) {
			return evidence, domain.ErrConflict
		}
		if err := r.process.ObserveOperationAbsent(ctx, evidence.OperationKey); err != nil {
			return evidence, err
		}
	}
	return evidence, nil
}
func (r *Runner) RemoveRuntime(ctx context.Context, req domain.RuntimeCleanup) error {
	evidence, err := r.cleanupEvidence(ctx, req)
	if err != nil {
		return err
	}
	if evidence.Handle.ID == "" {
		return nil
	}
	return r.process.RemoveOperation(ctx, evidence.OperationKey, evidence.Handle)
}
func (r *Runner) ObserveRuntimeRemoved(ctx context.Context, req domain.RuntimeCleanup) error {
	evidence, err := r.cleanupEvidence(ctx, req)
	if err != nil {
		return err
	}
	if evidence.Handle.ID == "" {
		return nil
	}
	return r.process.ObserveOperationRemoved(ctx, evidence.OperationKey, evidence.Handle)
}
