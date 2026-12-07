//go:build darwin

package app

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"testing"
)

func assertAdvisoryCollected(t *testing.T, ctx context.Context, r *daemonRuntime, run domain.RunID) {
	t.Helper()
	var checks []domain.Effect
	err := r.store.Transact(ctx, func(tx ports.StateTx) error { var e error; checks, e = tx.EffectsForRun(ctx, run); return e })
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range checks {
		if e.Kind != "advisory_check" {
			continue
		}
		count++
		if e.State != "succeeded" || e.ExecutionTries != 1 {
			t.Fatal(e)
		}
	}
	if count != 1 {
		t.Fatal("retransmission executed duplicate advisory checks", count)
	}
}
