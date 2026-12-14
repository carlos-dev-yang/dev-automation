package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"time"
)

func (s *Service) callEvent(ctx context.Context, tx ports.StateTx, a domain.Attempt, kind, payload string) error {
	return tx.AppendEvent(ctx, domain.Event{RunID: a.RunID, EntityID: string(a.ID), Kind: kind, Payload: payload, CreatedAt: s.now().UnixMilli()})
}

// RecordFrame stores provisional telemetry. Collection re-parses the durable output even
// if the observer could not write, and only collection settles the reservation.
func (s *Service) RecordFrame(run domain.RunID, id domain.AttemptID, kind string, u domain.ExecutionUsage) {
	if kind != "message" && kind != "total" {
		return
	}
	raw, err := domain.EncodeStrict(u)
	if err == nil {
		s.observeCall(domain.Attempt{ID: id, RunID: run}, kind, string(raw))
	}
}
func (s *Service) observeCall(a domain.Attempt, kind, data string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadAttempt(ctx, a.ID)
		if err != nil || current.RunID != a.RunID || current.Status == domain.AttemptExited {
			return err
		}
		return s.callEvent(ctx, tx, current, "call."+kind, data)
	})
}
func (s *Service) callTimelines(ctx context.Context, id domain.RunID, calls []domain.Call) error {
	index := map[string]*domain.CallTimeline{}
	for i, c := range calls {
		if c.Run == id && c.Attempt != "" {
			t := &domain.CallTimeline{Status: "unobserved"}
			calls[i].Timeline = t
			index[string(c.Attempt)] = t
		}
	}
	var cursor int64
	for {
		events, err := s.store.Events(ctx, id, cursor)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			break
		}
		for _, e := range events {
			cursor = e.Sequence
			if t := index[e.EntityID]; t != nil {
				applyCallEvent(t, e)
			}
		}
	}
	for _, c := range calls {
		if c.Attempt != "" {
			verifyTimeline(c)
		}
	}
	return nil
}
func verifyTimeline(c domain.Call) {
	if t := c.Timeline; t != nil && t.Recorded != 0 && t.Status != "conflict" {
		t.Status = "missing"
		if c.Tokens.Input != nil {
			t.Status = "verified"
		}
		if u := t.Provisional; u != nil && u.InputTokens.Known && (c.Tokens.Input == nil || *c.Tokens.Input != u.InputTokens.Value || c.Tokens.Output == nil || *c.Tokens.Output != u.OutputTokens.Value) {
			t.Status = "conflict"
		}
	}
}
func applyCallEvent(t *domain.CallTimeline, e domain.Event) {
	switch e.Kind {
	case "attempt.allocated":
		t.Reserved = e.CreatedAt
	case "call.started":
		t.Started = e.CreatedAt
	case "mcp.submit":
		t.Submitted = e.CreatedAt
	case "call.message":
		t.Message = e.CreatedAt
	case "call.total":
		if t.Observed != 0 {
			t.Status = "conflict"
			return
		}
		t.Observed = e.CreatedAt
		var u domain.ExecutionUsage
		if domain.DecodeStrict([]byte(e.Payload), &u) == nil && u.InputTokens.Known {
			t.Provisional = &u
			t.Status = "observed"
		}
	case "call.stop_requested":
		t.Requested = e.CreatedAt
		t.Reason = e.Payload
	case "call.stopped":
		t.Stopped = e.CreatedAt
	case "call.parsed":
		t.Parsed = e.CreatedAt
	case "call.recorded":
		t.Recorded = e.CreatedAt
	case "call.aggregated":
		t.Aggregated = e.CreatedAt
	case "mcp.guide", "mcp.read":
		var d domain.Delivery
		if domain.DecodeStrict([]byte(e.Payload), &d) == nil {
			t.Delivered += d.Bytes
			if d.Replay || d.Reread {
				t.Repeated += d.Bytes
			}
		}
	}
}

type streamingHost interface {
	DecideObserved(context.Context, string, domain.Profile, []byte, func(string, domain.ExecutionUsage)) (domain.ChatDecision, domain.ExecutionUsage, error)
}

func (s *Service) observeHost(ctx context.Context, id string, profile domain.Profile, input []byte) (domain.ChatDecision, domain.ExecutionUsage, error) {
	host, ok := s.chatHost.(streamingHost)
	if !ok {
		return s.chatHost.Decide(ctx, id, profile, input)
	}
	return host.DecideObserved(ctx, id, profile, input, func(kind string, u domain.ExecutionUsage) {
		if kind != "message" && kind != "total" {
			return
		}
		raw, err := domain.EncodeStrict(u)
		if err != nil {
			return
		}
		event := domain.Event{Kind: "call." + kind, CreatedAt: s.now().UnixMilli(), Payload: string(raw)}
		save, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.store.Transact(save, func(tx ports.StateTx) error {
			pending, err := tx.ReadChat(save, id)
			if err != nil {
				return err
			}
			if pending.Status != "reserved" || pending.Call.ID != "chat:"+id || pending.Call.Timeline == nil {
				return domain.ErrConflict
			}
			applyCallEvent(pending.Call.Timeline, event)
			return tx.RecordHostTiming(save, id, *pending.Call.Timeline)
		})
	})
}
func (s *Service) saveHostOutcome(ctx context.Context, tx ports.StateTx, t domain.ChatTurn) error {
	pending, err := tx.ReadChat(ctx, t.Binding.ID)
	if err != nil {
		return err
	}
	if pending.Status != "reserved" || pending.Call.ID != t.Call.ID || pending.Call.Prompt != t.Call.Prompt || pending.Call.Timeline == nil {
		return domain.ErrConflict
	}
	v := pending.Call.Timeline
	v.Parsed = t.Call.Ended
	v.Recorded = s.now().UnixMilli()
	v.Aggregated = v.Recorded
	t.Call.Timeline = v
	verifyTimeline(t.Call)
	return tx.WriteChat(ctx, t, 1)
}
