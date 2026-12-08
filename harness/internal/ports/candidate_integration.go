package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type CandidateIntegrationInspector interface {
	InspectCandidateIntegration(context.Context, domain.CandidateIntegrationRequest) (domain.CandidateIntegrationObservation, error)
}
