package domain

import (
	"encoding/json"
	"math"
)

type ChannelNotificationCursor struct {
	AccountID    string `json:"account_id"`
	Owner        string `json:"owner"`
	Version      int64  `json:"version"`
	LastSequence int64  `json:"last_sequence"`
}

func (c ChannelNotificationCursor) Valid() bool {
	return channelComponent(c.AccountID) && channelComponent(c.Owner) && c.Version >= 0 && c.Version < math.MaxInt64 && c.LastSequence >= 0 && (c.Version != 0 || c.LastSequence == 0)
}

type ChannelNotificationHead struct {
	RunID      RunID
	DeliveryID string
	Version    int64
}

func (h ChannelNotificationHead) Valid() bool {
	return h.RunID != "" && channelComponent(h.DeliveryID) && h.Version > 0 && h.Version < math.MaxInt64
}

type ChannelNotificationResult struct {
	Cursor   ChannelNotificationCursor
	Scanned  int
	Prepared []string
}

// StateHash ignores internal version/event churn while keeping the Run, user
// decision, result status, and independent finalization status in the identity.
// An actionable question retains RunVersion because answering requires it.
func (n ChannelNotice) StateHash() string {
	n.Event = EventNotice{RunID: n.Event.RunID}
	if n.Question == nil {
		n.RunVersion = 0
	}
	raw, _ := json.Marshal(n)
	return channelDigest("notice-state-v1", string(raw))
}
