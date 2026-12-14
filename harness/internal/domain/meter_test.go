package domain

import "testing"

func TestMeterScope(t *testing.T) {
	a := Call{ID: "a", Tokens: Meter(ExecutionUsage{InputTokens: KnownInt64{Known: true, Value: 50}, CachedInputTokens: KnownInt64{Known: true, Value: 20}, OutputTokens: KnownInt64{Known: true}, SourceKey: "test"})}
	b := Call{ID: "b", Tokens: Meter(ExecutionUsage{})}
	l := LedgerOf([]Call{a, b, a})
	if len(l.Calls) != 2 || l.Missing != 1 || l.Input == nil || *l.Input != 50 || l.Output == nil || *l.Output != 0 || a.Tokens.Cache != "partial" || b.Tokens.Input != nil || a.Tokens.Reasoning != nil {
		t.Fatal(l)
	}
	if LedgerOf([]Call{b}).Input != nil {
		t.Fatal("unobserved reported as zero")
	}
}

func TestWindowStopExcludedFromNormalLatency(t *testing.T) {
	elapsed := int64(42)
	normal := Call{Model: "test", ID: "normal", Result: "exited", Elapsed: &elapsed, Timeline: &CallTimeline{Submitted: 100, Stopped: 120, Recorded: 130}}
	capped := Call{Model: "test", ID: "capped", Result: "exited", Elapsed: &elapsed, Timeline: &CallTimeline{Submitted: 100, Requested: 120100, Stopped: 120120, Recorded: 120130, Reason: "submission_window"}}
	timing := LedgerOf([]Call{normal, capped, normal}).Timing
	if len(timing) != 1 || timing[0].Calls != 2 || timing[0].Normal != 1 || timing[0].WindowStops != 1 || timing[0].PostMedian == nil || *timing[0].PostMedian != 20 {
		t.Fatal(timing)
	}
}
