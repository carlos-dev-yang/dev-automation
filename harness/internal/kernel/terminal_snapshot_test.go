package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestTerminalSnapshotDetectsReplacementDuringVerification(t *testing.T) {
	a := terminalSnapshot{batches: []domain.EvaluationBatch{{ID: "checked", Version: 1}}, candidates: []domain.Candidate{{AttemptID: "producer"}}}
	if !sameTerminalSnapshot(a, a) {
		t.Fatal("unchanged")
	}
	b := a
	b.batches = []domain.EvaluationBatch{{ID: "checked", Version: 2}}
	if sameTerminalSnapshot(a, b) {
		t.Error("batch replaced")
	}
	b = a
	b.candidates = []domain.Candidate{{AttemptID: "other"}}
	if sameTerminalSnapshot(a, b) {
		t.Error("producer replaced")
	}
}
