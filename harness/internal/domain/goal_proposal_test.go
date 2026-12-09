package domain_test

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestNaturalGoalProposalsKeepInferenceSeparateFromMutationApproval(t *testing.T) {
	inquiry, err := domain.ProposeNaturalGoal("현재 구조를 설명해줘")
	if err != nil || inquiry.Goal != domain.GoalAnswer || inquiry.Routing.Grade != "lean" || inquiry.NeedsConfirmation {
		t.Fatal(inquiry, err)
	}
	change, err := domain.ProposeNaturalGoal("src/main.go의 간단한 오류를 수정해줘")
	if err != nil || change.Goal != domain.GoalValidated || !change.NeedsConfirmation || change.Routing.RiskReviewed || change.Routing.Assessment.Intent != "code" {
		t.Fatal(change, err)
	}
	ambiguous, err := domain.ProposeNaturalGoal("그거 처리해줘")
	if err != nil || !ambiguous.NeedsConfirmation || ambiguous.Question == "" {
		t.Fatal(ambiguous, err)
	}
	risk, err := domain.ProposeNaturalGoal("main 브랜치에 merge하고 배포해줘")
	if err != nil || !risk.NeedsConfirmation || risk.Goal != domain.GoalValidated || len(risk.Routing.Assessment.RiskFlags) == 0 {
		t.Fatal("remote authority inferred", risk, err)
	}
	ask, err := domain.ParseChannelCommand("현재 구조를 설명해줘")
	if err != nil || ask.Action != "ask" || ask.Routing == nil || ask.Routing.Grade != "lean" {
		t.Fatal(ask, err)
	}
	work, err := domain.ParseChannelCommand("/work lean src/main.go 간단한 오류를 수정해줘")
	if err != nil || work.Action != "work" || work.Routing == nil || !work.Routing.RiskReviewed || !work.Routing.Assessment.SingleSlice {
		t.Fatal(work, err)
	}
}
