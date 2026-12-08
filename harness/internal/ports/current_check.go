package ports

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// CurrentCheckReader returns nil for an observed absence; absence is not PASS.
// A returned check preserves non-success and suite re-request states.
type CurrentCheckReader interface {
	ReadCurrentCheck(context.Context, domain.CurrentCheckRequest) (*domain.RemoteCheckObservation, error)
}
