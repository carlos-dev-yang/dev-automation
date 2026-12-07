package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// CheckRunner returns a result only after execution is quiescent and evidence is
// durable. An error leaves the issued effect unresolved. Recover never starts
// external execution; bounded pure artifact checks may recompute fixed inputs.
type CheckRunner interface {
	Execute(context.Context, domain.CheckExecution) (domain.CheckResult, error)
	Recover(context.Context, domain.CheckExecution) (domain.CheckResult, error)
}

type TargetInspector interface {
	ObserveTarget(context.Context, domain.Resource, string) (domain.TargetObservation, error)
}

// CheckCaptureProvider registers the concrete runner's capture before spawning.
type CheckCaptureProvider interface {
	DescribeCheckCapture(domain.CheckExecution) (domain.CheckCapture, error)
}

// ArtifactCheckRunner performs only bounded pure validation and evidence I/O.
// Validate checks the complete supported definition before an effect is issued.
type ArtifactCheckRunner interface {
	CheckRunner
	Validate(domain.CheckExecution) error
}
