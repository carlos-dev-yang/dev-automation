package kernel

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestManagedProof(t *testing.T) {
	for _, tc := range []struct {
		guide, submit string
		want          bool
	}{{"a", "a", true}, {"", "", false}, {"a", "", false}, {"", "a", false}, {"b", "a", false}, {"a", "b", false}} {
		var p managedProof
		p.observe("a", domain.EventNotice{EntityID: tc.guide, Kind: "mcp.guide"})
		p.observe("a", domain.EventNotice{EntityID: tc.submit, Kind: "mcp.submit"})
		if p.complete() != tc.want {
			t.Fatal(tc)
		}
	}
}
