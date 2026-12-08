package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"unicode/utf8"
)

// ChannelIdentity comes from an authenticated transport, not from message text or a
// model's proposal. The initial binding supports project owners only.
type ChannelIdentity struct {
	Channel         string `json:"channel"`
	AccountID       string `json:"account_id"`
	ConversationID  string `json:"conversation_id"`
	ExternalActorID string `json:"external_actor_id"`
}

func channelComponent(s string) bool {
	return s != "" && len(s) <= 256 && strings.TrimSpace(s) == s && utf8.ValidString(s) && !strings.ContainsAny(s, "\x00\r\n")
}
func (s ChannelIdentity) Valid() bool {
	return (s.Channel == "telegram" || s.Channel == "local") && channelComponent(s.AccountID) && channelComponent(s.ConversationID) && channelComponent(s.ExternalActorID)
}
func channelDigest(parts ...string) string {
	raw, _ := json.Marshal(parts)
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}
func (s ChannelIdentity) Key() string {
	return channelDigest(s.Channel, s.AccountID, s.ConversationID, s.ExternalActorID)
}

type ChannelBindingCommand struct {
	CommandID        string          `json:"command_id"`
	Identity         ChannelIdentity `json:"identity"`
	ProjectID        string          `json:"project_id"`
	ExpectedRevision int64           `json:"expected_revision"`
	Enabled          bool            `json:"enabled"`
	Reason           string          `json:"reason"`
}

func (c ChannelBindingCommand) Valid() bool {
	return channelComponent(c.CommandID) && c.Identity.Valid() && ValidProjectID(c.ProjectID) && c.ExpectedRevision >= 0 && c.ExpectedRevision < math.MaxInt64 && strings.TrimSpace(c.Reason) != "" && len(c.Reason) <= 4096
}

type ChannelBindingRecord struct {
	Command   ChannelBindingCommand `json:"command"`
	Owner     string                `json:"owner"`
	Revision  int64                 `json:"revision"`
	CreatedAt int64                 `json:"created_at"`
}

func (r ChannelBindingRecord) Valid() bool {
	return r.Command.Valid() && r.Owner != "" && r.Revision == r.Command.ExpectedRevision+1 && r.CreatedAt > 0
}

type InboundEnvelope struct {
	Identity    ChannelIdentity `json:"identity"`
	MessageID   string          `json:"message_id"`
	Text        string          `json:"text"`
	Payload     string          `json:"payload"`
	Attachments []Attachment    `json:"attachments"`
	ReplyTo     string          `json:"reply_to,omitempty"`
	ReceivedAt  int64           `json:"received_at"`
}

func (e InboundEnvelope) Valid() bool {
	if !e.Identity.Valid() || !channelComponent(e.MessageID) || e.ReceivedAt <= 0 || e.Text == "" || len(e.Text) > 128<<10 || len(e.Payload) > 128<<10 || !utf8.ValidString(e.Text) || !utf8.ValidString(e.Payload) || len(e.Attachments) > 32 || e.ReplyTo != "" && !channelComponent(e.ReplyTo) {
		return false
	}
	for _, a := range e.Attachments {
		if a.Ref == "" || a.Hash == "" || len(a.Ref) > 4096 || len(a.Hash) > 256 || !utf8.ValidString(a.Ref) || !utf8.ValidString(a.Hash) {
			return false
		}
	}
	return true
}
func (e InboundEnvelope) Source() string {
	return "channel:" + channelDigest(e.Identity.Channel, e.Identity.AccountID, e.Identity.ConversationID)
}

// MessageKey excludes the actor: conflicting authors of one external message
// cannot claim separate intake identities.
func (e InboundEnvelope) MessageKey() string { return channelDigest(e.Source(), e.MessageID) }

type ChannelGoalRequest struct {
	Envelope                InboundEnvelope `json:"envelope"`
	ExpectedBindingRevision int64           `json:"expected_binding_revision"`
	Goal                    CompletionGoal  `json:"goal"`
	Routing                 *RoutingRequest `json:"routing,omitempty"`
}

func (r ChannelGoalRequest) Valid() bool {
	return r.Envelope.Valid() && r.ExpectedBindingRevision > 0 && r.Goal.Valid() && (r.Routing == nil || r.Routing.Valid())
}
func (r ChannelGoalRequest) Hash() string {
	r.Envelope.ReceivedAt = 0 // delivery time can differ on transport replay
	raw, _ := json.Marshal(r)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type ChannelIntakeReceipt struct {
	Request     ChannelGoalRequest   `json:"request"`
	Binding     ChannelBindingRecord `json:"binding"`
	RequestHash string               `json:"request_hash"`
	RunID       RunID                `json:"run_id"`
	IntakeHash  string               `json:"intake_hash"`
	AcceptedAt  int64                `json:"accepted_at"`
}

func (r ChannelIntakeReceipt) Valid() bool {
	return r.Request.Valid() && r.Binding.Valid() && r.Binding.Command.Enabled && r.Binding.Command.Identity == r.Request.Envelope.Identity && r.Binding.Revision == r.Request.ExpectedBindingRevision && r.RequestHash == r.Request.Hash() && r.RunID != "" && len(r.IntakeHash) == 71 && strings.HasPrefix(r.IntakeHash, "sha256:") && r.AcceptedAt > 0
}
