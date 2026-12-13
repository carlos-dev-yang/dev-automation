package domain

import "testing"

func TestPinnedTierPolicy(t *testing.T) {
	cap := ExecutorCapability{Version: "1", Models: []string{"m"}, Efforts: []string{"low", "high"}}
	p := TierPolicy{Version: "v1", Provider: "codex", CLI: "1", Tiers: map[Tier]Profile{Light: {"m", "low"}, "WORK.LIGHT": {"m", "low"}, "REVIEW.DEEP": {"m", "high"}}}
	if err := p.Supported(cap); err != nil {
		t.Fatal(err)
	}
	w := WorkflowSettings{Name: "quick-code", Roles: []RolePolicy{{Mode: "work"}, {Mode: "evaluate"}}}
	req := &ChatBinding{Tier: "WORK.LIGHT", Review: "REVIEW.DEEP", Version: "v1"}
	a, err := p.Assign(w, req)
	if err != nil || a.Roles[0].Effort != "low" || a.Roles[1].Effort != "high" || w.Roles[1].Model != "" {
		t.Fatal(a, err)
	}
	p.Tiers[Light] = Profile{"missing", "high"}
	if p.Supported(cap) == nil {
		t.Fatal("unsupported activation")
	}
	req.Review = "WORK.LIGHT"
	if _, err := p.Assign(w, req); err == nil {
		t.Fatal("role confusion")
	}
}

func TestChatPolicyWire(t *testing.T) {
	p := TierPolicy{Version: "one", Provider: "codex", CLI: "1", Tiers: TierTable{Light: {"m", "low"}}}
	raw, err := EncodeStrict(p)
	if err != nil {
		t.Fatal(err)
	}
	var q TierPolicy
	if DecodeStrict(raw, &q) != nil || !q.Valid() || p.Tiers[Light] != q.Tiers[Light] {
		t.Fatal(q)
	}
	if DecodeStrict([]byte(`[{"tier":"CHAT.LIGHT"},{"tier":"CHAT.LIGHT"}]`), &q.Tiers) == nil {
		t.Fatal("duplicate")
	}
}
