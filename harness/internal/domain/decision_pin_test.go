package domain

import (
	"strings"
	"testing"
)

func TestDecisionPin(t *testing.T) {
	p := DecisionPin{ID: "D1", Project: "p", Path: "d.md", OID: strings.Repeat("a", 40)}
	body := "<!-- rd-decision " + `{"id":"D1","version":"1","source":"d.md","topic":"t","workflow":"inquiry","state":"approved","project":"p"} -->` + "\noriginal"
	if _, err := p.Extract([]byte(body)); err != nil {
		t.Fatal(err)
	}
	old := p
	if _, err := p.Extract([]byte(body + " changed")); err == nil {
		t.Fatal("silent change")
	}
	p = old
	if _, err := p.Extract([]byte(body + "\n" + body)); err == nil {
		t.Fatal("ambiguous id")
	}
	p = DecisionPin{ID: old.ID, Project: old.Project, Path: old.Path, OID: old.OID}
	if _, err := p.Extract([]byte("unrelated\n" + body)); err != nil || p.SectionHash != old.SectionHash || p.FileHash == old.FileHash {
		t.Fatal(p, err)
	}
}
