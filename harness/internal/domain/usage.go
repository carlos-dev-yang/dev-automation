package domain

// ExecutionUsage records a provider total once per Attempt. Unknown is distinct
// from an observed zero; nested/subagent reports must not be added to this total.
type ExecutionUsage struct {
	ReasoningTokens   KnownInt64 `json:"reasoning_output_tokens,omitzero"`
	CacheWriteTokens  KnownInt64 `json:"cache_write_input_tokens,omitzero"`
	ElapsedMillis     KnownInt64 `json:"elapsed_millis"`
	SourceKey         string     `json:"source_key"`
	InputTokens       KnownInt64 `json:"input_tokens"`
	CachedInputTokens KnownInt64 `json:"cached_input_tokens"`
	OutputTokens      KnownInt64 `json:"output_tokens"`
	CostMicros        KnownInt64 `json:"cost_micros"`
	Currency          string     `json:"currency"`
}

func (u ExecutionUsage) Valid() bool {
	observed := false
	for _, field := range []KnownInt64{u.ReasoningTokens, u.CacheWriteTokens, u.ElapsedMillis, u.InputTokens, u.CachedInputTokens, u.OutputTokens, u.CostMicros} {
		if field.Value < 0 || (!field.Known && field.Value != 0) {
			return false
		}
		observed = observed || field.Known
	}
	if observed && u.SourceKey == "" {
		return false
	}
	if u.CachedInputTokens.Known && (!u.InputTokens.Known || u.CachedInputTokens.Value > u.InputTokens.Value) {
		return false
	}
	if u.ReasoningTokens.Known && (!u.OutputTokens.Known || u.ReasoningTokens.Value > u.OutputTokens.Value) {
		return false
	}
	if u.CostMicros.Known {
		return len(u.Currency) == 3
	}
	return u.Currency == ""
}
