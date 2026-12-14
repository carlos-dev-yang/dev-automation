package domain

// Tokens records one inclusive turn total. Cache reads and reasoning are
// subsets, never additional input/output. Missing prices are not zero.
type Tokens struct {
	Input      *int64 `json:"input"`
	Cached     *int64 `json:"cache_read"`
	Created    *int64 `json:"cache_write"`
	Output     *int64 `json:"output"`
	Reasoning  *int64 `json:"reasoning"`
	Cache      string `json:"cache_hit"`
	Source     string `json:"source"`
	ListMicros *int64 `json:"api_list_micros"`
	CostMicros *int64 `json:"actual_micros"`
	Currency   string `json:"currency,omitempty"`
}

func Measured(x KnownInt64) *int64 {
	if !x.Known {
		return nil
	}
	return &x.Value
}
func Meter(u ExecutionUsage) Tokens {
	t := Tokens{Input: Measured(u.InputTokens), Output: Measured(u.OutputTokens), Cached: Measured(u.CachedInputTokens), Created: Measured(u.CacheWriteTokens), Reasoning: Measured(u.ReasoningTokens), Source: u.SourceKey, Cache: "unknown", CostMicros: Measured(u.CostMicros), Currency: u.Currency}
	if t.Cached != nil && t.Input != nil {
		switch *t.Cached {
		case 0:
			t.Cache = "miss"
		case *t.Input:
			t.Cache = "full"
		default:
			t.Cache = "partial"
		}
	}
	return t
}

type Call struct {
	Timeline       *CallTimeline `json:"timeline,omitempty"`
	ID             string        `json:"call_id"`
	Parent         string        `json:"parent_call,omitempty"`
	Request        string        `json:"request_id"`
	Run            RunID         `json:"run_id,omitempty"`
	Attempt        AttemptID     `json:"attempt_id,omitempty"`
	Stage          string        `json:"stage"`
	Role           string        `json:"role"`
	Tier           string        `json:"tier,omitempty"`
	Policy         string        `json:"policy"`
	CLI            string        `json:"cli"`
	Model          string        `json:"requested_model"`
	Effort         string        `json:"requested_effort"`
	ObservedModel  *string       `json:"observed_model"`
	ObservedEffort *string       `json:"observed_effort"`
	Started        int64         `json:"started_ms"`
	Ended          int64         `json:"ended_ms"`
	Elapsed        *int64        `json:"elapsed_ms"`
	Result         string        `json:"result"`
	Prompt         ArtifactRef   `json:"stdin"`
	InputStatus    string        `json:"input_status"`
	Missing        string        `json:"missing,omitempty"`
	Tokens         Tokens        `json:"tokens"`
}
type Ledger struct {
	Timing    []ModelTiming `json:"model_timing,omitempty"`
	HostCalls *Budget       `json:"host_calls,omitempty"`
	Calls     []Call        `json:"calls"`
	Missing   int           `json:"missing_turns"`
	Input     *int64        `json:"observed_input"`
	Output    *int64        `json:"observed_output"`
	Scope     string        `json:"scope"`
}

func LedgerOf(calls []Call) Ledger {
	l := Ledger{Scope: "unique observed CLI turn totals; partial when missing_turns > 0"}
	seen := map[string]bool{}
	var in, out int64
	for _, c := range calls {
		if seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		if c.Stage == "chat" {
			if l.HostCalls == nil {
				l.HostCalls = &Budget{Limit: MaxChatTurns}
			}
			l.HostCalls.Spent++
		}
		l.Calls = append(l.Calls, c)
		if c.Tokens.Input == nil || c.Tokens.Output == nil {
			l.Missing++
			continue
		}
		in += *c.Tokens.Input
		out += *c.Tokens.Output
		l.Input = &in
		l.Output = &out
	}
	l.Timing = modelTimings(l.Calls)
	return l
}

type CallTimeline struct {
	Reserved    int64           `json:"reserved_ms"`
	Started     int64           `json:"started_ms"`
	Submitted   int64           `json:"submitted_ms"`
	Message     int64           `json:"message_ms"`
	Observed    int64           `json:"usage_ms"`
	Requested   int64           `json:"stop_requested_ms"`
	Reason      string          `json:"stop_reason,omitempty"`
	Stopped     int64           `json:"stop_confirmed_ms"`
	Parsed      int64           `json:"parsed_ms"`
	Recorded    int64           `json:"recorded_ms"`
	Aggregated  int64           `json:"aggregated_ms"`
	Status      string          `json:"usage_status"`
	Provisional *ExecutionUsage `json:"provisional,omitempty"`
	Delivered   int64           `json:"mcp_bytes"`
	Repeated    int64           `json:"repeated_bytes"`
}
