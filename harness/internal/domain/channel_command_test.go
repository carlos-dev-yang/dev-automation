package domain_test

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestChannelCommandsKeepExplicitTargetsAndFreeAnswer(t *testing.T) {
	answer, err := domain.ParseChannelCommand("/answer run-1 7 decision-2 첫 줄\n\t다음 줄 ")
	if err != nil || answer.Action != "answer" || answer.RunID != "run-1" || answer.RunVersion != 7 || answer.DecisionID != "decision-2" || answer.Answer != "첫 줄\n\t다음 줄 " {
		t.Fatal(answer, err)
	}
	cancel, err := domain.ParseChannelCommand("/cancel run-1 7")
	if err != nil || cancel.Action != "cancel" || cancel.RunID != "run-1" || cancel.RunVersion != 7 || cancel.Answer != "" {
		t.Fatal(cancel, err)
	}
	ask, err := domain.ParseChannelCommand("/ask 현재 코드 설명")
	if err != nil || ask.Action != "ask" || ask.RunID != "" {
		t.Fatal(ask, err)
	}
	for _, text := range []string{"/ask", "/answer run-1 7 question", "/answer run-1 0 question value", "/cancel run-1 01", "/cancel run-1 7 extra", "/cancel run-1", "/cancel run-1 9223372036854775808"} {
		if _, err := domain.ParseChannelCommand(text); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Fatal("malformed command accepted", text, err)
		}
	}
	for _, text := range []string{"바로 코드를 바꿔", "/ask@another_bot 무언가", "/approve all", "/new 코드 수정"} {
		if _, err := domain.ParseChannelCommand(text); !errors.Is(err, domain.ErrUnsupported) {
			t.Fatal("unsupported command inferred authority", text, err)
		}
	}
}

func TestChannelScopeRequiresExplicitConfirmation(t *testing.T) {
	for _, prefix := range []string{"/answer", "/answer-scope"} {
		c, err := domain.ParseChannelCommand(prefix + " run 3 decision permission 권한")
		if err != nil || c.Action != "answer" || c.Answer != "permission 권한" || c.ScopeConfirmed != (prefix == "/answer-scope") {
			t.Fatal(c, err)
		}
	}
}
