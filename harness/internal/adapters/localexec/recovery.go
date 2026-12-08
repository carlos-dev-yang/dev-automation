package localexec

import (
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Fresh work must start at its pinned baseline. Explicit decision resumes and
// submission finalization retain their existing dirty-work continuation rules.
// Load has already verified this immutable contract and its binding/evidence.
func verifyRecoveryStart(r domain.StartRequest, input contextassembly.PreparedInput, before gitadapter.Snapshot) error {
	if !r.Mutable || r.Purpose != "work" {
		return nil
	}
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(input.Contract, &contract); err != nil {
		return err
	}
	if contract.Recovery == nil {
		return nil
	}
	baseline := contract.Recovery.Failure.Candidate
	if input.Manifest.Progress != nil {
		baseline = *input.Manifest.Progress
	}
	if baseline.Target.Kind != domain.TargetCommit || baseline.Target.Commit == nil || baseline.Generation != r.Binding.Generation || before.Dirty || before.OID != baseline.Target.Commit.OID {
		return domain.ErrConflict
	}
	return nil
}
