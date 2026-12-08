package domain

import (
	"encoding/json"
	"slices"
	"strconv"
)

// ChannelNotice is a frozen status/decision projection. It omits raw request
// text, answers, event payloads, logs, and provider credentials. Question is an
// optional bounded preview of the current kernel Decision.
type ChannelNotice struct {
	Question           *ChannelQuestion `json:"question,omitempty"`
	Event              EventNotice      `json:"event"`
	RunVersion         int64            `json:"run_version"`
	RunStatus          RunStatus        `json:"run_status"`
	Goal               CompletionGoal   `json:"goal"`
	WaitReason         string           `json:"wait_reason"`
	CancelRequested    bool             `json:"cancel_requested"`
	FinalizationStatus string           `json:"finalization_status,omitempty"`
	DecisionID         string           `json:"decision_id,omitempty"`
	DecisionStatus     string           `json:"decision_status,omitempty"`
}

func ChannelNoticeEvent(kind string) bool {
	return slices.Contains([]string{"run.accepted", "decision.opened", "decision.answered", "run.waiting", "run.cancel_requested", "run.terminal", "finalization.complete", "finalization.blocked", "budget.waiting", "planning.suspended", "development.approval_waiting", "development.activation_blocked", "run.sync_approval"}, kind)
}

func (n ChannelNotice) Valid() bool {
	if n.Question != nil && (!n.Question.Valid() || !channelComponent(n.DecisionID) || n.DecisionStatus != "open" || n.CancelRequested || n.RunStatus.Terminal()) {
		return false
	}
	return n.Event.RunID != "" && n.Event.Sequence > 0 && ChannelNoticeEvent(n.Event.Kind) && n.RunVersion > 0 && n.Goal.Valid() && slices.Contains([]RunStatus{RunIntake, RunPlanning, RunActive, RunWaiting, RunStopping, RunDone, RunFailed, RunCancelled}, n.RunStatus) && len(n.WaitReason) <= 256 && (n.FinalizationStatus == "" || slices.Contains([]string{"pending", "running", "blocked", "complete"}, n.FinalizationStatus)) && (n.Event.Kind != "decision.opened" || n.Question != nil || (channelComponent(n.DecisionID) && n.DecisionID == n.Event.EntityID && slices.Contains([]string{"open", "answered"}, n.DecisionStatus)))
}

type ChannelDeliveryObservation struct {
	RetryAfterSeconds int64  `json:"retry_after_seconds,omitempty"`
	ClaimID           string `json:"claim_id"`
	Outcome           string `json:"outcome"`
	ExternalMessageID string `json:"external_message_id,omitempty"`
	FailureCode       string `json:"failure_code,omitempty"`
}

func (o ChannelDeliveryObservation) Valid() bool {
	if !channelComponent(o.ClaimID) || o.RetryAfterSeconds < 0 || (o.RetryAfterSeconds != 0 && (o.Outcome != "not_sent" || o.FailureCode != "rate_limited")) {
		return false
	}
	switch o.Outcome {
	case "sent":
		return channelComponent(o.ExternalMessageID) && o.FailureCode == ""
	case "not_sent":
		return o.ExternalMessageID == "" && slices.Contains([]string{"not_configured", "provider_rejected", "rate_limited", "cancelled_before_dispatch"}, o.FailureCode)
	case "unknown":
		return o.ExternalMessageID == "" && slices.Contains([]string{"transport_error", "invalid_response", "interrupted"}, o.FailureCode)
	default:
		return false
	}
}

type ChannelDelivery struct {
	ID                      string                      `json:"id"`
	Version                 int64                       `json:"version"`
	OriginMessageKey        string                      `json:"origin_message_key"`
	Binding                 ChannelBindingRecord        `json:"binding"`
	Notice                  ChannelNotice               `json:"notice"`
	Status                  string                      `json:"status"`
	ClaimID                 string                      `json:"claim_id,omitempty"`
	DispatchBindingRevision int64                       `json:"dispatch_binding_revision,omitempty"`
	Observation             *ChannelDeliveryObservation `json:"observation,omitempty"`
	CreatedAt               int64                       `json:"created_at"`
	UpdatedAt               int64                       `json:"updated_at"`
}

func ChannelDeliveryID(id RunID, sequence int64) string {
	return channelDigest("delivery-v1", string(id), strconv.FormatInt(sequence, 10))
}

// ContentHash fixes the destination and message basis independently of send state.
func (d ChannelDelivery) ContentHash() string {
	raw, _ := json.Marshal(struct {
		Origin  string
		Binding ChannelBindingRecord
		Notice  ChannelNotice
	}{d.OriginMessageKey, d.Binding, d.Notice})
	return channelDigest(string(raw))
}

func (d ChannelDelivery) Valid() bool {
	if !d.Notice.Valid() || !d.Binding.Valid() || !d.Binding.Command.Enabled || d.OriginMessageKey == "" || d.ID != ChannelDeliveryID(d.Notice.Event.RunID, d.Notice.Event.Sequence) || d.Version <= 0 || d.CreatedAt <= 0 || d.UpdatedAt <= 0 {
		return false
	}
	if d.Status == "pending" || d.Status == "cancelled" {
		return d.ClaimID == "" && d.DispatchBindingRevision == 0 && d.Observation == nil
	}
	if !channelComponent(d.ClaimID) || d.DispatchBindingRevision < d.Binding.Revision {
		return false
	}
	if d.Status == "sending" {
		return d.Observation == nil
	}
	if d.Observation == nil || !d.Observation.Valid() || d.Observation.ClaimID != d.ClaimID {
		return false
	}
	return (d.Status == "sent" && d.Observation.Outcome == "sent") || (d.Status == "failed" && d.Observation.Outcome == "not_sent") || (d.Status == "unknown" && d.Observation.Outcome == "unknown")
}
