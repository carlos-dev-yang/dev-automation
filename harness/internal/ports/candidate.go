package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type CandidateCollector interface {
	Capture(context.Context, domain.CandidateCapture) (domain.CandidateObservation, error)
}
