package app

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"os"
)

type runtimeCleaners struct{ execution, checks ports.RuntimeCleaner }

func (c runtimeCleaners) forResource(r domain.Resource) (ports.RuntimeCleaner, error) {
	switch r.Kind {
	case "local_execution":
		return c.execution, nil
	case "check_capture":
		return c.checks, nil
	default:
		return nil, domain.ErrUnsupported
	}
}
func (c runtimeCleaners) RemoveRuntime(ctx context.Context, req domain.RuntimeCleanup) error {
	cleaner, err := c.forResource(req.Resource)
	if err != nil {
		return err
	}
	return cleaner.RemoveRuntime(ctx, req)
}
func (c runtimeCleaners) ObserveRuntimeRemoved(ctx context.Context, req domain.RuntimeCleanup) error {
	cleaner, err := c.forResource(req.Resource)
	if err != nil {
		return err
	}
	return cleaner.ObserveRuntimeRemoved(ctx, req)
}
func selectedEnvironment(names []string) []string {
	var env []string
	for _, name := range names {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}
