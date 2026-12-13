package domain

import (
	"encoding/json"
	"slices"
)

// ChannelReply is a non-Run response tied to an actual reception, never a synthetic Run.
type ChannelReply struct {
	Text                    string                      `json:"text,omitempty"`
	ID                      string                      `json:"id"`
	AccountID               string                      `json:"account_id"`
	UpdateSequence          int64                       `json:"update_sequence"`
	UpdateHash              string                      `json:"update_hash"`
	SourceMessageKey        string                      `json:"source_message_key"`
	SourceHash              string                      `json:"source_hash"`
	Binding                 ChannelBindingRecord        `json:"binding"`
	Reason                  string                      `json:"reason"`
	Version                 int64                       `json:"version"`
	Status                  string                      `json:"status"`
	ClaimID                 string                      `json:"claim_id,omitempty"`
	DispatchBindingRevision int64                       `json:"dispatch_binding_revision,omitempty"`
	Observation             *ChannelDeliveryObservation `json:"observation,omitempty"`
	CreatedAt               int64                       `json:"created_at"`
	UpdatedAt               int64                       `json:"updated_at"`
}

func ChannelReplyID(source string) string { return channelDigest("reply-v1", source) }
func ChannelReplyReason(reason string) bool {
	return slices.Contains([]string{"invalid_command", "chat", "command_unavailable", "target_unavailable", "stale_target"}, reason)
}
func (r ChannelReply) ContentHash() string {
	raw, _ := json.Marshal(struct {
		AccountID                                string
		UpdateSequence                           int64
		UpdateHash, SourceMessageKey, SourceHash string
		Binding                                  ChannelBindingRecord
		Reason                                   string
	}{r.AccountID, r.UpdateSequence, r.UpdateHash, r.SourceMessageKey, r.SourceHash, r.Binding, r.Reason})
	if r.Text != "" {
		return channelDigest(string(raw), r.Text)
	}
	return channelDigest(string(raw))
}

func (r ChannelReply) Valid() bool {
	if (r.Reason == "chat") != (r.Text != "") {
		return false
	}
	if !r.Binding.Valid() || !r.Binding.Command.Enabled || r.AccountID != r.Binding.Command.Identity.AccountID || r.UpdateSequence <= 0 || !channelComponent(r.UpdateHash) || !channelComponent(r.SourceHash) || !channelComponent(r.SourceMessageKey) || r.ID != ChannelReplyID(r.SourceMessageKey) || !ChannelReplyReason(r.Reason) || r.Version <= 0 || r.CreatedAt <= 0 || r.UpdatedAt <= 0 {
		return false
	}
	return validChannelDispatch(r.Status, r.ClaimID, r.DispatchBindingRevision, r.Binding.Revision, r.Observation)
}
