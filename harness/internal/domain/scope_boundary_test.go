package domain

import "testing"

func TestScopeBoundary(t *testing.T) {
	s := AssessScope("동일 오타 수정", []string{"a", "b"})
	if s.Outcomes != 1 || s.Design != "lean" {
		t.Fatal(s)
	}
	h := AssessScope("완료 판정", []string{"a"})
	if h.ApplyAdvice([]byte("{}")) || h.Cost != "high" {
		t.Fatal(h)
	}
	if !h.ApplyAdvice([]byte(`{"results":["x"],"dependencies":[],"unknowns":[],"failure_cost":"ordinary","reason":"short","design":"lean","verification":"direct"}`)) || h.Verification != "deep" {
		t.Fatal(h)
	}
}
