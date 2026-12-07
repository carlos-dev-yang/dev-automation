package domain_test

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
	"testing"
)

func TestResponseEnvelopeBudgetDoesNotRelaxRequestBudget(t *testing.T) {
	raw := []byte(`{"body":"` + strings.Repeat("a", 1<<20) + `"}`)
	var value struct {
		Body string `json:"body"`
	}
	if err := domain.DecodeStrict(raw, &value); err == nil {
		t.Fatal("request size floor relaxed")
	}
	if err := domain.DecodeStrictBounded(raw, &value, 4<<20); err != nil {
		t.Fatal("response envelope cannot wrap valid large content", err)
	}
	if err := domain.DecodeStrictBounded([]byte(`{"body":"a","body":"b"}`), &value, 4<<20); err == nil {
		t.Fatal("response duplicate keys accepted")
	}
	if err := domain.DecodeStrictBounded(raw, &value, 64<<20); err == nil {
		t.Fatal("unbounded decoder policy accepted")
	}
}
