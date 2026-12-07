package localexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/ownedfs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type cleanupReceipt struct {
	RawOutput   domain.ArtifactRef     `json:"raw_output"`
	NoDirectory bool                   `json:"no_directory"`
	ResourceID  string                 `json:"resource_id"`
	RunID       domain.RunID           `json:"run_id"`
	Runtime     domain.RuntimeSpec     `json:"runtime"`
	Directory   ownedfs.Identity       `json:"directory"`
	Handle      domain.ExecutionHandle `json:"handle"`
	Input       domain.ArtifactRef     `json:"input"`
	Output      domain.ArtifactRef     `json:"output"`
	Transcript  domain.ArtifactRef     `json:"transcript"`
	PrivateCWD  bool                   `json:"private_cwd"`
	Removed     bool                   `json:"removed"`
}

func (e *Executor) RemoveRuntime(ctx context.Context, r domain.RuntimeCleanup) error {
	if err := e.validateCleanup(ctx, r); err != nil {
		return err
	}
	id := operationID(r.Resource.Runtime.OperationKey)
	if err := e.root.MkdirAll("retired", 0700); err != nil {
		return err
	}
	name := "retired/" + id + ".json"
	receipt, err := e.cleanupReceipt(r, name)
	if err != nil {
		return err
	}
	if !sameCleanup(receipt, r) {
		return domain.ErrConflict
	}
	if receipt.NoDirectory {
		if _, err := e.root.Lstat(id); !errors.Is(err, os.ErrNotExist) {
			return domain.ErrConflict
		}
	}
	if receipt.Removed {
		if _, err := e.root.Lstat(id); !errors.Is(err, os.ErrNotExist) {
			return domain.ErrConflict
		}
		return nil
	}
	// Process cleanup has its own durable tombstone. Repeating this action after
	// a crash cannot adopt a new process/directory with the same operation name.
	if err := e.removeProcess(ctx, r); err != nil {
		return err
	}
	allowed := map[string]bool{"execution.json": false, "schema.json": false, "report.json": false}
	if receipt.PrivateCWD {
		allowed["cwd"] = true
	}
	if !receipt.NoDirectory {
		if err := ownedfs.Remove(e.root, id, receipt.Directory, allowed); err != nil {
			return err
		}
	}
	receipt.Removed = true
	return e.saveCleanup(name, receipt, false)
}
func (e *Executor) removeProcess(ctx context.Context, r domain.RuntimeCleanup) error {
	spec := r.Resource.Runtime
	h := process.Handle{ID: operationID(spec.OperationKey), PID: r.Attempt.Handle.PID, GroupID: r.Attempt.Handle.GroupID, StartIdentity: r.Attempt.Handle.StartIdentity}
	if r.Attempt.StartOutcome == "not_started" {
		if h.PID != 0 || h.StartIdentity != "" {
			return domain.ErrConflict
		}
		observed, err := e.process.Lookup(ctx, spec.OperationKey)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if observed.PID != 0 || observed.StartIdentity != "" {
			return domain.ErrConflict
		}
		h = observed
	}
	return e.process.RemoveOperation(ctx, spec.OperationKey, h)
}
func (e *Executor) validateCleanup(ctx context.Context, r domain.RuntimeCleanup) error {
	x, a := r.Resource, r.Attempt
	if x.Kind != "local_execution" || x.Ownership != "exclusive" || x.CleanupPhase != "post_run" || x.State != "retiring" || x.Runtime == nil || !x.Runtime.Valid() || x.Runtime.Adapter != "local" || x.ID != "execution:"+string(a.ID) || x.OwnerRunID != a.RunID || x.Runtime.AttemptID != a.ID || x.Runtime.Path != filepath.Join(e.path, operationID(x.Runtime.OperationKey)) || a.Status != domain.AttemptExited || !a.CleanupComplete || a.InputRef != r.Input.ID || a.OutputRef != r.Output.ID || a.TranscriptRef != r.Transcript.ID {
		return domain.ErrConflict
	}
	if a.StartOutcome != "not_started" && a.RawOutputRef == "" {
		return domain.ErrEvidenceUnavailable
	}
	if a.RawOutputRef != "" {
		if r.RawOutput.ID != a.RawOutputRef {
			return domain.ErrConflict
		}
		if err := e.evidence.Verify(ctx, r.RawOutput); err != nil {
			return err
		}
	}
	for _, ref := range []domain.ArtifactRef{r.Input, r.Output, r.Transcript} {
		if err := e.evidence.Verify(ctx, ref); err != nil {
			return err
		}
	}
	return contextassembly.VerifyStored(ctx, e.evidence, r.Input)
}
func (e *Executor) cleanupReceipt(r domain.RuntimeCleanup, name string) (cleanupReceipt, error) {
	var receipt cleanupReceipt
	raw, err := e.readFile(name)
	if err == nil {
		err = domain.DecodeStrict(raw, &receipt)
		return receipt, err
	}
	if !errors.Is(err, os.ErrNotExist) {
		return receipt, err
	}
	id := domain.ExecutionIdentity{AttemptID: r.Attempt.ID, OperationKey: r.Resource.Runtime.OperationKey, Handle: r.Attempt.Handle}
	record, err := e.record(id)
	if errors.Is(err, os.ErrNotExist) && r.Attempt.StartOutcome == "not_started" {
		if _, statErr := e.root.Lstat(operationID(id.OperationKey)); !errors.Is(statErr, os.ErrNotExist) {
			return receipt, domain.ErrConflict
		}
		receipt = cleanupReceipt{RawOutput: r.RawOutput, NoDirectory: true, ResourceID: r.Resource.ID, RunID: r.Attempt.RunID, Runtime: *r.Resource.Runtime, Handle: r.Attempt.Handle, Input: r.Input, Output: r.Output, Transcript: r.Transcript}
		return receipt, e.saveCleanup(name, receipt, true)
	}
	if err != nil {
		return receipt, err
	}
	if record.Runtime.Runtime == nil || *record.Runtime.Runtime != *r.Resource.Runtime || record.Runtime.ID != r.Resource.ID || record.Runtime.OwnerRunID != r.Attempt.RunID || record.Input != r.Input {
		return receipt, domain.ErrConflict
	}
	directory, err := ownedfs.Inspect(e.root, operationID(id.OperationKey))
	if err != nil {
		return receipt, err
	}
	receipt = cleanupReceipt{RawOutput: r.RawOutput, ResourceID: r.Resource.ID, RunID: r.Attempt.RunID, Runtime: *r.Resource.Runtime, Directory: directory, Handle: r.Attempt.Handle, Input: r.Input, Output: r.Output, Transcript: r.Transcript, PrivateCWD: record.Resource == nil}
	return receipt, e.saveCleanup(name, receipt, true)
}
func (e *Executor) saveCleanup(name string, receipt cleanupReceipt, create bool) error {
	raw, err := domain.EncodeStrict(receipt)
	if err != nil {
		return err
	}
	return ownedfs.WriteReceipt(e.root, name, raw, create)
}
func sameCleanup(c cleanupReceipt, r domain.RuntimeCleanup) bool {
	return c.RawOutput == r.RawOutput && c.ResourceID == r.Resource.ID && c.RunID == r.Attempt.RunID && c.Runtime == *r.Resource.Runtime && c.Handle == r.Attempt.Handle && c.Input == r.Input && c.Output == r.Output && c.Transcript == r.Transcript
}

// ObserveRuntimeRemoved is read-only recovery: it requires the durable deletion
// intent and actual absence. Absence without a receipt never proves ownership.
func (e *Executor) ObserveRuntimeRemoved(ctx context.Context, r domain.RuntimeCleanup) error {
	if err := e.validateCleanup(ctx, r); err != nil {
		return err
	}
	id := operationID(r.Resource.Runtime.OperationKey)
	raw, err := e.readFile("retired/" + id + ".json")
	if err != nil {
		return err
	}
	var receipt cleanupReceipt
	if err := domain.DecodeStrict(raw, &receipt); err != nil {
		return err
	}
	if !sameCleanup(receipt, r) {
		return domain.ErrConflict
	}
	if _, err := e.root.Lstat(id); !errors.Is(err, os.ErrNotExist) {
		return domain.ErrConflict
	}
	h := process.Handle{ID: id, PID: r.Attempt.Handle.PID, GroupID: r.Attempt.Handle.GroupID, StartIdentity: r.Attempt.Handle.StartIdentity}
	if r.Attempt.StartOutcome == "not_started" {
		if h.PID != 0 || h.StartIdentity != "" {
			return domain.ErrConflict
		}
		if _, err := e.process.Lookup(ctx, r.Resource.Runtime.OperationKey); errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	return e.process.ObserveOperationRemoved(ctx, r.Resource.Runtime.OperationKey, h)
}
