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
