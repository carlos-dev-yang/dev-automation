package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type AgentExecutor interface {
	DescribeRuntime(domain.StartRequest) (domain.RuntimeSpec, error)
	Start(context.Context, domain.StartRequest) (domain.StartObservation, error)
	Observe(context.Context, domain.ExecutionIdentity) (domain.Observation, error)
	Stop(context.Context, domain.ExecutionIdentity, string) (domain.Observation, error)
	Collect(context.Context, domain.ExecutionIdentity) (domain.ExecutionCollection, error)
}
