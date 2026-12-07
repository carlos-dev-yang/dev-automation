package lifecycle_test

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"testing"
	"time"
)

func TestManagementSurvivesWorkCancellationButCannotOutliveDaemon(t *testing.T) {
	lifetime, end := context.WithCancel(context.Background())
	defer end()
	work, cancel := context.WithCancel(lifecycle.Bind(context.Background(), lifetime))
	management, done := context.WithTimeout(lifecycle.Detach(work), time.Second)
	defer done()
	cancel()
	if management.Err() != nil {
		t.Fatal("work cancellation discarded cleanup")
	}
	end()
	select {
	case <-management.Done():
		if !errors.Is(management.Err(), context.Canceled) {
			t.Fatal(management.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("detached management ignored daemon shutdown")
	}
	next, stop := context.WithTimeout(lifecycle.Detach(management), time.Second)
	defer stop()
	if next.Err() == nil {
		t.Fatal("nested record context escaped expired lifetime")
	}
}
