package telegram

import (
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTelegramQuestionShowsBoundedDetailsAndExactFreeAnswerTarget(t *testing.T) {
	for _, long := range []bool{false, true} {
		details := domain.DecisionDetails{Question: "어떤 API를 사용할까요?", Options: []string{"stable", "preview"}, Recommendation: "stable", Impact: "같은 Run에서 선택한 API로 계속 진행합니다."}
		if long {
			details.Question = strings.Repeat("긴 질문입니다 ", 800)
		}
		preview := domain.PreviewChannelQuestion(details)
		d := sendFixture()
		d.Notice.RunStatus = domain.RunWaiting
		d.Notice.RunVersion = 17
		d.Notice.DecisionID = "decision-2"
		d.Notice.DecisionStatus = "open"
		d.Notice.Question = &preview
		c := telegramFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/getMe") {
				writeBotIdentity(w)
				return
			}
			var body struct {
				Text      string `json:"text"`
				ParseMode string `json:"parse_mode"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			if !strings.Contains(body.Text, preview.Question) || !strings.Contains(body.Text, "stable") || !strings.Contains(body.Text, details.Impact) || !strings.Contains(body.Text, "/answer run-1 17 decision-2 <자유 답변>") || body.ParseMode != "" || !utf8.ValidString(body.Text) || utf8.RuneCountInString(body.Text) > 4096 {
				t.Error("question content/answer target lost", body)
			}
			if long && !strings.Contains(body.Text, "일부 축약") {
				t.Error("truncation hidden", body.Text)
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 88, "from": map[string]any{"id": 123456, "is_bot": true}, "chat": map[string]any{"id": -987654, "type": "supergroup"}, "text": body.Text}})
		})
		if err := c.Verify(t.Context()); err != nil {
			t.Fatal(err)
		}
		result, err := c.Send(t.Context(), d)
		if err != nil || result.Outcome != "sent" {
			t.Fatal(result, err)
		}
	}
}
