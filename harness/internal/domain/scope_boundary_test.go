package domain

import "testing"

func TestScopeBoundary(t *testing.T) {
	s := AssessScope("동일 오타 수정", []string{"a", "b"})
	if s.Outcomes != 2 || s.Design != "standard" || s.Uncertainty != "high" {
		t.Fatal(s)
	}
	if AssessScope("완료 판정 permission 권한", []string{"labels.json"}).Cost != "ordinary" {
		t.Fatal("wording set risk")
	}
	h := AssessScope("", []string{"kernel/claim.go"})
	if h.ApplyAdvice([]byte("{}")) || h.Cost != "high" {
		t.Fatal(h)
	}
	if !h.ApplyAdvice([]byte(`{"results":["x"],"dependencies":[],"unknowns":[],"failure_cost":"ordinary","reason":"short","design":"lean","verification":"direct"}`)) || h.Verification != "deep" {
		t.Fatal(h)
	}
}

func TestAdviceRebindsOnlyObservedScope(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		paths, unknowns, dependencies []string
		ready                         bool
	}{
		{"one outcome", []string{"a", "b"}, []string{}, []string{}, true},
		{"no source", nil, []string{}, []string{}, false},
		{"unknown", []string{"a", "b"}, []string{"meaning"}, []string{}, false},
		{"dependency", []string{"a", "b"}, []string{}, []string{"migration"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := AssessScope("", tc.paths)
			scope.Cost = "high"
			scope.Verification = "deep"
			scope.OID = "observed"
			raw, err := EncodeStrict(ScopeAdvice{Results: []string{"one"}, Dependencies: tc.dependencies, Unknowns: tc.unknowns, Cost: "ordinary", Reason: "same behavior", Design: "lean", Verification: "direct"})
			if err != nil || !scope.ApplyAdvice(raw) {
				t.Fatal(err)
			}
			if (scope.Uncertainty == "low") != tc.ready || (scope.Design == "lean") != tc.ready || scope.Verification != "deep" {
				t.Fatal(scope)
			}
		})
	}
}
