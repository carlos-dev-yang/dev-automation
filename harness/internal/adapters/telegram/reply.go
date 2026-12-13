package telegram

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (c *Client) validReply(r domain.ChannelReply) bool {
	i := r.Binding.Command.Identity
	return r.Valid() && i.Channel == "telegram" && i.AccountID == c.accountID && telegramID(i.ConversationID, true) && telegramID(i.ExternalActorID, false)
}
func (c *Client) CheckReply(r domain.ChannelReply) error {
	if !c.validReply(r) || (r.Status != "pending" && r.Status != "sending") {
		return domain.ErrInvalidRequest
	}
	if !c.verified.Load() {
		return domain.ErrUnsupported
	}
	return nil
}
func (c *Client) SendReply(ctx context.Context, r domain.ChannelReply) (domain.ChannelDeliveryObservation, error) {
	if !c.validReply(r) || r.Status != "sending" {
		return domain.ChannelDeliveryObservation{}, domain.ErrInvalidRequest
	}
	text := r.Text
	if text == "" {
		text = refusalText(r.Reason)
	}
	return c.sendPlain(ctx, r.Binding.Command.Identity, r.ClaimID, text)
}

func refusalText(reason string) string {
	detail := map[string]string{
		"invalid_command":     "명령의 대상 또는 필수 정보가 부족합니다. 형식을 확인해 새 메시지로 요청해 주세요.",
		"command_unavailable": "이 요청을 해석할 수 없습니다. 현재는 명시 명령을 사용해 주세요.",
		"target_unavailable":  "이 대화에서 처리할 수 있는 작업이나 질문을 확인하지 못했습니다. 대상을 확인해 주세요.",
		"stale_target":        "작업 또는 질문의 상태가 변경되었습니다. 최신 상태와 질문을 확인한 뒤 새 메시지로 답해 주세요.",
	}[reason]
	return "요청을 실행하지 않았습니다.\n" + detail + "\n\n질문: /ask <내용>\n취소: /cancel <Run> <현재 version>\n답변: /answer <Run> <현재 version> <Decision> <자유 답변>"
}
