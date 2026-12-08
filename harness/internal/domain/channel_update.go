package domain

import (
	"encoding/json"
	"math"
	"slices"
)

// ChannelUpdate preserves an observed transport item even when it cannot become
// a command. Observation alone is not admission or permission to advance offset.
type ChannelUpdate struct {
	Channel       string           `json:"channel"`
	AccountID     string           `json:"account_id"`
	Sequence      int64            `json:"sequence"`
	Payload       string           `json:"payload"`
	ReceivedAt    int64            `json:"received_at"`
	Envelope      *InboundEnvelope `json:"envelope,omitempty"`
	RejectionCode string           `json:"rejection_code,omitempty"`
}

func (u ChannelUpdate) Valid() bool {
	if u.Channel != "telegram" || !channelComponent(u.AccountID) || u.Sequence <= 0 || u.Sequence == math.MaxInt64 || u.ReceivedAt <= 0 || len(u.Payload) > 128<<10 || !json.Valid([]byte(u.Payload)) {
		return false
	}
	if u.Envelope != nil {
		e := u.Envelope
		return u.RejectionCode == "" && e.Valid() && e.Identity.Channel == u.Channel && e.Identity.AccountID == u.AccountID && e.Payload == u.Payload && e.ReceivedAt == u.ReceivedAt
	}
	return slices.Contains([]string{"unsupported_update", "unsupported_identity", "unsupported_content", "unsupported_thread", "invalid_message"}, u.RejectionCode)
}

func (u ChannelUpdate) Hash() string {
	// Provider payload is normalized by the adapter; delivery time is not identity.
	u.ReceivedAt = 0
	if u.Envelope != nil {
		e := *u.Envelope
		e.ReceivedAt = 0
		u.Envelope = &e
	}
	raw, _ := json.Marshal(u)
	return channelDigest(string(raw))
}
