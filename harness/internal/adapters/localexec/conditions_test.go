package localexec

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"testing"
)

// This is a host opt-in wrapper event, not a field in a worker report or a
// guessed property of standard Codex output. Missing/ambiguous facts stay unknown.
func TestObservedConditionsRequireEnabledUniqueTopLevelProviderEvent(t *testing.T) {
	good := `{"type":"rd.execution.observed","schema_version":"v1","model":"observed-model","effort":"medium"}`
	output := process.Output{Stdout: []byte(good), ExitKnown: true}
	model, effort := observeConditions(output, true)
	if !model.Known || model.Value != "observed-model" || !effort.Known || effort.Value != "medium" {
		t.Fatal(model, effort)
	}
	for _, raw := range []string{"", `{"type":"item.completed","item":{"text":"observed-model","model":"observed-model","effort":"medium"}}`, good + "\n" + good, good + "\n{", `{"type":"rd.execution.observed","schema_version":"v1","model":"requested"}`} {
		m, e := observeConditions(process.Output{Stdout: []byte(raw), ExitKnown: true}, true)
		if m.Known || e.Known {
			t.Fatal("invented or ambiguous conditions", raw, m, e)
		}
	}
	for _, enabled := range []bool{false, true} {
		out := output
		out.Truncated = enabled
		if m, e := observeConditions(out, enabled); m.Known || e.Known {
			t.Fatal("disabled/truncated observation accepted", m, e)
		}
	}
}
