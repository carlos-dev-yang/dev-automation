package localexec

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestUsageAcceptsOnlyOneUnambiguousProviderTotal(t *testing.T) {
	good := `{"type":"turn.completed","usage":{"input_tokens":12,"cached_input_tokens":5,"output_tokens":4}}`
	usage := observeUsage(process.Output{Stdout: []byte(good), ExitKnown: true})
	if !usage.InputTokens.Known || usage.InputTokens.Value != 12 || usage.OutputTokens.Value != 4 || usage.CachedInputTokens.Value != 5 || usage.CostMicros.Known {
		t.Fatal(usage)
	}
	for _, raw := range []string{"", `{"type":"turn.completed","usage":{"input_tokens":12}}`, `{"type":"turn.completed","usage":{"input_tokens":12,"input_tokens":1,"output_tokens":4}}`, `{"type":"turn.completed","usage":{"input_tokens":-1,"output_tokens":4}}`, good + "\n" + good, good + "\n{", `{"type":"turn.completed","usage":{"input_tokens":12,"output_tokens":4,"cached_input_tokens":13}}`, `{"type":"turn.completed","usage":{"input_tokens":9223372036854775808,"output_tokens":4}}`} {
		got := observeUsage(process.Output{Stdout: []byte(raw), ExitKnown: true})
		if got.InputTokens.Known || got.OutputTokens.Known || got.CostMicros.Known {
			t.Fatal("invented usage", raw, got)
		}
	}
	for _, out := range []process.Output{{Stdout: []byte(good), Truncated: true, ExitKnown: true}, {Stdout: []byte(good)}} {
		if got := observeUsage(out); got.InputTokens.Known {
			t.Fatal("partial stream total", got)
		}
	}
	nested := `{"type":"item.completed","item":{"usage":{"input_tokens":100,"output_tokens":100}}}` + "\n" + good
	if got := observeUsage(process.Output{Stdout: []byte(nested), ExitKnown: true}); got.InputTokens.Value != 12 {
		t.Fatal("nested usage double-counted", got)
	}
}

func TestUsageProviderDecember(t *testing.T) {
	raw := []byte(`{"type":"turn.completed","usage":{"input_tokens":178886,"cached_input_tokens":148736,"cache_write_input_tokens":0,"output_tokens":1401,"reasoning_output_tokens":0}}`)
	got := observeUsage(process.Output{Stdout: raw, ExitKnown: true})
	if !got.ReasoningTokens.Known || !got.CacheWriteTokens.Known || !got.InputTokens.Known || got.InputTokens.Value != 178886 || got.CachedInputTokens.Value != 148736 || got.OutputTokens.Value != 1401 || got.CostMicros.Known {
		t.Fatal(got)
	}
}

func TestStreamingUsageNeedsCompleteFrame(t *testing.T) {
	e := Executor{}
	var seen []domain.ExecutionUsage
	e.BindFrames(func(_ domain.RunID, _ domain.AttemptID, _ string, u domain.ExecutionUsage) { seen = append(seen, u) })
	feed := e.stream(domain.StartRequest{})
	feed([]byte(`{"type":"turn.completed","usage":{"input_tokens":10,`))
	feed([]byte(`"output_tokens":4}}`))
	if len(seen) != 0 {
		t.Fatal("partial frame counted")
	}
	feed([]byte("\n"))
	if len(seen) != 1 || seen[0].InputTokens.Value != 10 || seen[0].OutputTokens.Value != 4 {
		t.Fatal(seen)
	}
}
