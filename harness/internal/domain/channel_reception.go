package domain

import (
	"encoding/json"
	"math"
	"slices"
)

type ChannelReceptionReceipt struct {
	Update      ChannelUpdate `json:"update"`
	UpdateHash  string        `json:"update_hash"`
	Owner       string        `json:"owner"`
	Disposition string        `json:"disposition"`
	Reason      string        `json:"reason,omitempty"`
	RunID       RunID         `json:"run_id,omitempty"`
	MessageKey  string        `json:"message_key,omitempty"`
	RecordedAt  int64         `json:"recorded_at"`
}

func (r ChannelReceptionReceipt) SourceMessageKey() string {
	if r.Update.Envelope == nil {
		return ""
	}
	return r.Update.Envelope.MessageKey()
}

func (r ChannelReceptionReceipt) Valid() bool {
	if !r.Update.Valid() || r.UpdateHash != r.Update.Hash() || !channelComponent(r.Owner) || r.RecordedAt <= 0 {
		return false
	}
	if r.Disposition == "rejected" {
		transport := r.Update.Envelope == nil && r.Update.RejectionCode != "" && r.Reason == ""
		command := r.Update.Envelope != nil && slices.Contains([]string{"binding_unavailable", "invalid_command", "chat", "command_unavailable", "target_unavailable", "stale_target"}, r.Reason)
		return (transport || command) && r.RunID == "" && r.MessageKey == ""
	}
	return r.Disposition == "accepted" && r.Reason == "" && r.Update.Envelope != nil && r.RunID != "" && r.MessageKey == r.Update.Envelope.MessageKey()
}

type ChannelCursor struct {
	AccountID    string `json:"account_id"`
	Owner        string `json:"owner"`
	Version      int64  `json:"version"`
	NextOffset   int64  `json:"next_offset"`
	LastUpdateAt int64  `json:"last_update_at"`
}

func (c ChannelCursor) Valid() bool {
	return channelComponent(c.AccountID) && channelComponent(c.Owner) && c.Version >= 0 && c.Version < math.MaxInt64 && c.NextOffset >= 0 && c.NextOffset < math.MaxInt64 && c.LastUpdateAt >= 0 && (c.Version > 0 || c.NextOffset == 0 && c.LastUpdateAt == 0) && (c.NextOffset == 0 || c.LastUpdateAt > 0)
}

// PollOffset uses zero after long idle because the provider may choose a lower
// random ID. This retrieves unconfirmed items without discarding the backlog.
func (c ChannelCursor) PollOffset(now int64) int64 {
	if c.LastUpdateAt > 0 && now > c.LastUpdateAt && now-c.LastUpdateAt >= 7*24*60*60*1000 {
		return 0
	}
	return c.NextOffset
}

func (e InboundEnvelope) Hash() string {
	e.ReceivedAt = 0
	raw, _ := json.Marshal(e)
	return channelDigest(string(raw))
}
