package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChannelQuestionPreviewIsBoundedAndKeepsActionVersionInStateIdentity(t *testing.T) {
	details := DecisionDetails{Question: strings.Repeat("선택해 주세요 ", 500), Options: []string{strings.Repeat("가", 500), "나", "다", "라", "마", "바", "사"}, Recommendation: strings.Repeat("가", 500), Impact: strings.Repeat("영향", 500)}
	preview := PreviewChannelQuestion(details)
	if !preview.Valid() || !preview.Truncated || len(preview.Options) != 6 || utf8.RuneCountInString(preview.Question) > 600 || utf8.RuneCountInString(preview.Options[0]) > 120 || utf8.RuneCountInString(preview.Recommendation) > 160 || utf8.RuneCountInString(preview.Impact) > 240 {
		t.Fatal(preview)
	}
	n := ChannelNotice{Event: EventNotice{RunID: "run-1"}, RunVersion: 3, RunStatus: RunWaiting, DecisionID: "decision-1", DecisionStatus: "open", Question: &preview}
	next := n
	next.RunVersion++
	if n.StateHash() == next.StateHash() {
		t.Fatal("changed answer precondition was suppressed")
	}
	n.Question = nil
	next.Question = nil
	if n.StateHash() != next.StateHash() {
		t.Fatal("legacy status pointer version churn produced another notification")
	}
}
