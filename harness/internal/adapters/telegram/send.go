package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// Send consumes the caller's durable claim once. This adapter has no memory-based
// deduplication: after an interrupted call the journal must be recovered, not sent again.
func (c *Client) Send(ctx context.Context, delivery domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
	identity := delivery.Binding.Command.Identity
	if !c.validDestination(delivery) || delivery.Status != "sending" {
		return domain.ChannelDeliveryObservation{}, domain.ErrInvalidRequest
	}
	text, err := renderNotice(delivery.Notice)
	if err != nil {
		return domain.ChannelDeliveryObservation{}, err
	}
	return c.sendPlain(ctx, identity, delivery.ClaimID, text)
}

// sendPlain shares the verified account, fixed endpoint, single HTTP write and
// exact response observation for Run notices and reception refusal replies.
func (c *Client) sendPlain(ctx context.Context, identity domain.ChannelIdentity, claimID, text string) (domain.ChannelDeliveryObservation, error) {
	result := domain.ChannelDeliveryObservation{ClaimID: claimID}
	if !c.verified.Load() {
		result.Outcome, result.FailureCode = "not_sent", "not_configured"
		return result, nil
	}
	if ctx.Err() != nil {
		result.Outcome, result.FailureCode = "not_sent", "cancelled_before_dispatch"
		return result, nil
	}
	payload := struct {
		ChatID             string `json:"chat_id"`
		Text               string `json:"text"`
		ProtectContent     bool   `json:"protect_content"`
		LinkPreviewOptions struct {
			IsDisabled bool `json:"is_disabled"`
		} `json:"link_preview_options"`
	}{ChatID: identity.ConversationID, Text: text, ProtectContent: true}
	payload.LinkPreviewOptions.IsDisabled = true
	raw, err := json.Marshal(payload)
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	response := c.call(ctx, "sendMessage", raw)
	result.Outcome, result.FailureCode = "unknown", "invalid_response"
	if response.failure != "" {
		result.FailureCode = response.failure
		return result, nil
	}
	if !*response.envelope.OK {
		if response.status == response.envelope.ErrorCode {
			switch response.status {
			case http.StatusTooManyRequests:
				if response.envelope.Parameters.RetryAfter >= 0 {
					result.Outcome, result.FailureCode, result.RetryAfterSeconds = "not_sent", "rate_limited", response.envelope.Parameters.RetryAfter
				}
			case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
				result.Outcome, result.FailureCode = "not_sent", "provider_rejected"
			}
		}
		return result, nil
	}
	if response.status != http.StatusOK {
		return result, nil
	}
	var message struct {
		ID   int64  `json:"message_id"`
		Text string `json:"text"`
		From struct {
			ID    int64 `json:"id"`
			IsBot bool  `json:"is_bot"`
		} `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	}
	if decodeProvider(response.envelope.Result, &message) != nil || message.ID <= 0 || !message.From.IsBot || strconv.FormatInt(message.From.ID, 10) != c.accountID || strconv.FormatInt(message.Chat.ID, 10) != identity.ConversationID || message.Text != text || (message.Chat.Type != "private" && message.Chat.Type != "group" && message.Chat.Type != "supergroup") {
		return result, nil
	}
	result.Outcome, result.FailureCode, result.ExternalMessageID = "sent", "", strconv.FormatInt(message.ID, 10)
	return result, nil
}

func renderNotice(n domain.ChannelNotice) (string, error) {
	if !n.Valid() {
		return "", domain.ErrInvalidRequest
	}
	status := map[domain.RunStatus]string{domain.RunIntake: "접수됨", domain.RunPlanning: "계획 중", domain.RunActive: "실행 중", domain.RunWaiting: "결정 또는 조치 필요", domain.RunStopping: "종료 확인 중", domain.RunFailed: "실패", domain.RunCancelled: "취소 완료"}[n.RunStatus]
	if n.RunStatus == domain.RunDone {
		status = map[domain.CompletionGoal]string{domain.GoalAnswer: "답변 완료", domain.GoalValidated: "검증 완료", domain.GoalSynced: "동기화 완료", domain.GoalPRReady: "PR 준비 완료", domain.GoalMerged: "병합 완료"}[n.Goal]
	}
	lines := []string{"작업 상태 알림", "작업: " + string(n.Event.RunID), "기록된 상태: " + status}
	if n.FinalizationStatus != "" {
		lines = append(lines, "정리: "+map[string]string{"pending": "대기 중", "running": "진행 중", "blocked": "조치 필요", "complete": "완료"}[n.FinalizationStatus])
	}
	if n.DecisionID != "" {
		lines = append(lines, "질문: "+n.DecisionID+" · "+map[string]string{"open": "답변 대기", "answered": "답변 접수됨"}[n.DecisionStatus])
	}
	if n.Question != nil {
		lines = append(lines, questionLines(n)...)
	}
	lines = append(lines, "현재 상태와 필요한 행동은 최신 작업 상태에서 확인하세요.")
	text := strings.Join(lines, "\n")
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > 4096 {
		return "", domain.ErrInvalidRequest
	}
	return text, nil
}

func questionLines(n domain.ChannelNotice) []string {
	q := n.Question
	lines := []string{q.Question}
	for _, option := range q.Options {
		lines = append(lines, "• "+option)
	}
	if q.Recommendation != "" {
		lines = append(lines, "제안: "+q.Recommendation)
	}
	lines = append(lines, "답변 영향: "+q.Impact)
	if q.Truncated {
		lines = append(lines, "일부 축약: 전체 질문과 선택지는 최신 작업 상태에서 확인하세요.")
	}
	lines = append(lines, "선택지 외의 자유 답변도 가능합니다.", "/answer "+string(n.Event.RunID)+" "+strconv.FormatInt(n.RunVersion, 10)+" "+n.DecisionID+" <자유 답변>", "기존 변경 범위와 위험 수준이 유지된다고 직접 확인한 경우에만 같은 형식으로 /answer-scope 를 사용하세요. 미확인 변경은 보류될 수 있습니다.", "답변 전 상태가 바뀌면 최신 질문을 확인해 주세요.")
	return lines
}

// CheckDelivery verifies local capability before a durable send right is issued.
func (c *Client) CheckDelivery(d domain.ChannelDelivery) error {
	if !c.validDestination(d) || (d.Status != "pending" && d.Status != "sending") {
		return domain.ErrInvalidRequest
	}
	if !c.verified.Load() {
		return domain.ErrUnsupported
	}
	_, err := renderNotice(d.Notice)
	return err
}

func (c *Client) validDestination(d domain.ChannelDelivery) bool {
	identity := d.Binding.Command.Identity
	return d.Valid() && identity.Channel == "telegram" && identity.AccountID == c.accountID && telegramID(identity.ConversationID, true) && telegramID(identity.ExternalActorID, false)
}
