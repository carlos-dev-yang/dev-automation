package domain_test

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestNaturalGoalProposalsKeepInferenceSeparateFromMutationApproval(t *testing.T) {
	for _, text := range []string{"현재 구조를 설명해줘", "main 브랜치에 merge하고 배포해줘", "그거 처리해줘", "src/main.go의 간단한 오류를 수정해줘"} {
		p, err := domain.ProposeNaturalGoal(text)
		if err != nil || p.Text != text || !p.NeedsConfirmation || p.Routing.RiskReviewed || p.Question == "" {
			t.Fatal(p, err)
		}
		if _, err = domain.ParseChannelCommand(text); !errors.Is(err, domain.ErrUnsupported) {
			t.Fatal("free text acquired command authority", err)
		}
	}
	work, err := domain.ParseChannelCommand("/work lean src/main.go 간단한 오류를 수정해줘")
	if err != nil || work.Action != "work" || work.Routing == nil || !work.Routing.RiskReviewed || !work.Routing.Assessment.SingleSlice {
		t.Fatal(work, err)
	}
}
