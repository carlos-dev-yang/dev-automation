package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type RulesetReader interface {
	ReadRuleset(context.Context, domain.RulesetRequest) (domain.RulesetObservation, error)
}
