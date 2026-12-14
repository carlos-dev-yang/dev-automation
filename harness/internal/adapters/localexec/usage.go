package localexec

import (
	"bytes"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Only the completed top-level turn's reported total is understood. Preserve
// unfamiliar/partial/ambiguous transcripts but never infer zero cost from them.
func observeUsage(out process.Output) domain.ExecutionUsage {
	unknown := domain.ExecutionUsage{SourceKey: "codex-jsonl-turn-total-v1", ElapsedMillis: out.ElapsedMillis}
	if out.Truncated || !out.ExitKnown {
		return unknown
	}
	var usage domain.ExecutionUsage
	seen := false
	for _, line := range bytes.Split(out.Stdout, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var envelope map[string]json.RawMessage
		if err := domain.DecodeStrict(line, &envelope); err != nil {
			return unknown
		}
		var kind string
		if err := json.Unmarshal(envelope["type"], &kind); err != nil {
			return unknown
		}
		if kind != "turn.completed" {
			continue
		}
		if seen {
			return unknown
		}
		seen = true
		var reported struct {
			Write     *int64 `json:"cache_write_input_tokens"`
			Reasoning *int64 `json:"reasoning_output_tokens"`
			Input     *int64 `json:"input_tokens"`
			Cached    *int64 `json:"cached_input_tokens"`
			Output    *int64 `json:"output_tokens"`
		}
		if err := domain.DecodeStrict(envelope["usage"], &reported); err != nil || reported.Input == nil || reported.Output == nil {
			return unknown
		}
		if (reported.Write != nil && *reported.Write < 0) || (reported.Reasoning != nil && (*reported.Reasoning < 0 || *reported.Reasoning > *reported.Output)) {
			return unknown
		}
		usage = unknown
		usage.InputTokens = domain.KnownInt64{Known: true, Value: *reported.Input}
		usage.OutputTokens = domain.KnownInt64{Known: true, Value: *reported.Output}
		if reported.Write != nil {
			usage.CacheWriteTokens = domain.KnownInt64{Known: true, Value: *reported.Write}
		}
		if reported.Reasoning != nil {
			usage.ReasoningTokens = domain.KnownInt64{Known: true, Value: *reported.Reasoning}
		}
		if reported.Cached != nil {
			usage.CachedInputTokens = domain.KnownInt64{Known: true, Value: *reported.Cached}
		}
		if !usage.Valid() {
			return unknown
		}
	}
	if !seen {
		return unknown
	}
	return usage
}

// BindFrames is wired once before dispatch. Never forward stdout text.
func (e *Executor) BindFrames(fn func(domain.RunID, domain.AttemptID, string, domain.ExecutionUsage)) {
	e.onFrame = fn
}
func (e *Executor) stream(r domain.StartRequest) func([]byte) {
	if e.onFrame == nil {
		return nil
	}
	return observeFrames(func(kind string, u domain.ExecutionUsage) { e.onFrame(r.RunID, r.AttemptID, kind, u) })
}
func observeFrames(observe func(string, domain.ExecutionUsage)) func([]byte) {
	if observe == nil {
		return nil
	}
	var pending []byte
	seen := 0
	return func(data []byte) {
		pending = append(pending, data...)
		for {
			i := bytes.IndexByte(pending, '\n')
			if i < 0 {
				return
			}
			line := pending[:i]
			pending = pending[i+1:]
			var frame struct {
				Type string
				Item struct{ Type string }
			}
			if json.Unmarshal(line, &frame) != nil {
				continue
			}
			switch frame.Type {
			case "item.completed":
				if frame.Item.Type == "agent_message" {
					observe("message", domain.ExecutionUsage{})
				}
			case "turn.completed":
				seen++
				if seen <= 2 {
					observe("total", observeUsage(process.Output{Stdout: line, ExitKnown: true}))
				}
			}
		}
	}
}
