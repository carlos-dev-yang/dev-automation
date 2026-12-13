package kernel

import (
	"context"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
)

// Resolve binding and existing receipts before starting any conversation.
// Recheck the same binding when publishing the reply or accepting a read.
func (s *Service) channelChat(ctx context.Context, actor string, u domain.ChannelUpdate) (domain.ChannelReceptionReceipt, error) {
	e := *u.Envelope
	b, err := s.ReadChannelBinding(ctx, actor, e.Identity)
	if err != nil || !b.Command.Enabled {
		return s.RejectUnadmittedChannelUpdate(ctx, actor, u)
	}
	source := fmt.Sprintf("%s:%d", e.Identity.Key(), b.Revision)
	parent := ""
	if e.ReplyTo != "" {
		ref := e
		ref.MessageID = e.ReplyTo
		parent = chatKey(actor, b.Command.ProjectID, source, ref.MessageKey())
	}
	v, err := s.Chat(ctx, actor, b.Command.ProjectID, source, e.MessageKey(), parent, e.Text)
	if errors.Is(err, domain.ErrUnsupported) || errors.Is(err, domain.ErrInvalidRequest) || errors.Is(err, domain.ErrNotFound) {
		return s.RejectUnadmittedChannelUpdate(ctx, actor, u)
	}
	if err != nil {
		return domain.ChannelReceptionReceipt{}, err
	}
	if v.Proposal != nil && v.Proposal.Goal == domain.GoalAnswer {
		req := domain.ChannelGoalRequest{Envelope: e, ExpectedBindingRevision: b.Revision, Goal: domain.GoalAnswer, Routing: &v.Proposal.Routing}
		if _, err = s.submitChannelGoal(ctx, actor, req, v.ID); err != nil {
			return domain.ChannelReceptionReceipt{}, err
		}
		return s.recordChannelReception(ctx, actor, u, false, nil)
	}
	return s.recordChannelReception(ctx, actor, u, true, &chatReply{binding: b, response: v})
}

type chatReply struct {
	binding  domain.ChannelBindingRecord
	response domain.ChatResponse
}

func (r *chatReply) message() string {
	switch r.response.Status {
	case "answer", "question":
		return "AI · " + r.response.Decision.Message
	case "proposed":
		return "실행 전 확인이 필요합니다. " + r.response.Proposal.Question
	}
	return "실행 보류 · " + r.response.Ledger.Calls[len(r.response.Ledger.Calls)-1].Result
}
func naturalUpdate(u domain.ChannelUpdate) bool {
	return u.Envelope != nil && !strings.HasPrefix(strings.TrimSpace(u.Envelope.Text), "/")
}
