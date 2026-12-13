package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"unicode/utf8"
)

type ChannelControlRequest struct {
	ScopeConfirmed          bool            `json:"scope_confirmed,omitempty"`
	Envelope                InboundEnvelope `json:"envelope"`
	ExpectedBindingRevision int64           `json:"expected_binding_revision"`
	Action                  string          `json:"action"`
	RunID                   RunID           `json:"run_id"`
	ExpectedRunVersion      int64           `json:"expected_run_version"`
	DecisionID              string          `json:"decision_id,omitempty"`
	Answer                  string          `json:"answer,omitempty"`
}

func (r ChannelControlRequest) Valid() bool {
	if !r.Envelope.Valid() || r.ExpectedBindingRevision <= 0 || r.RunID == "" || r.ExpectedRunVersion <= 0 {
		return false
	}
	switch r.Action {
	case "answer":
		return r.DecisionID != "" && len(r.DecisionID) <= 256 && r.Answer != "" && len(r.Answer) <= 128<<10 && utf8.ValidString(r.Answer)
	case "cancel":
		return r.DecisionID == "" && r.Answer == ""
	default:
		return false
	}
}
func (r ChannelControlRequest) Hash() string {
	r.Envelope.ReceivedAt = 0
	raw, _ := json.Marshal(r)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ChannelControlReceipt describes the state at command acceptance. Reading an
// old receipt never asserts that the Run remains in that state now.
type ChannelControlReceipt struct {
	Request       ChannelControlRequest `json:"request"`
	Binding       ChannelBindingRecord  `json:"binding"`
	RequestHash   string                `json:"request_hash"`
	RunID         RunID                 `json:"run_id"`
	ResultStatus  RunStatus             `json:"result_status"`
	ResultVersion int64                 `json:"result_version"`
	AcceptedAt    int64                 `json:"accepted_at"`
}

func (r ChannelControlReceipt) Valid() bool {
	return r.Request.Valid() && r.Binding.Valid() && r.Binding.Command.Enabled && r.Binding.Command.Identity == r.Request.Envelope.Identity && r.Binding.Revision == r.Request.ExpectedBindingRevision && r.RequestHash == r.Request.Hash() && r.RunID == r.Request.RunID && r.ResultVersion >= r.Request.ExpectedRunVersion && r.AcceptedAt > 0 && slices.Contains([]RunStatus{RunIntake, RunPlanning, RunActive, RunWaiting, RunStopping, RunDone, RunFailed, RunCancelled}, r.ResultStatus)
}
