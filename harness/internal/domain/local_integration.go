package domain

import (
	"encoding/hex"
	"strings"
)

type LocalIntegrationCommand struct {
	CommandID          string `json:"command_id"`
	ExpectedRunVersion int64  `json:"expected_run_version"`
	StableRef          string `json:"stable_ref"`
	ExpectedStableOID  string `json:"expected_stable_oid"`
	CandidateOID       string `json:"candidate_oid"`
	Reason             string `json:"reason"`
}

func (c LocalIntegrationCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || c.ExpectedRunVersion <= 0 || !strings.HasPrefix(c.StableRef, "refs/heads/") || strings.ContainsAny(c.StableRef, "\x00\r\n") || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	for _, oid := range []string{c.ExpectedStableOID, c.CandidateOID} {
		raw, err := hex.DecodeString(oid)
		if err != nil || (len(raw) != 20 && len(raw) != 32) || hex.EncodeToString(raw) != oid {
			return ErrInvalidRequest
		}
	}
	if len(c.ExpectedStableOID) != len(c.CandidateOID) {
		return ErrInvalidRequest
	}
	return nil
}

// LocalIntegration is a post-validation action, not a rewrite of the Run goal.
// Its fixed local policy does not claim remote protection or PR acceptance.
type LocalIntegration struct {
	FailureCode           string                  `json:"failure_code,omitempty"`
	ObservationActive     bool                    `json:"observation_active,omitempty"`
	ObservationRequestID  string                  `json:"observation_request_id,omitempty"`
	ObservationConsumedID string                  `json:"observation_consumed_id,omitempty"`
	ObservationSession    string                  `json:"observation_session,omitempty"`
	EffectID              EffectID                `json:"effect_id"`
	RunID                 RunID                   `json:"run_id"`
	Actor                 string                  `json:"actor"`
	PolicyVersion         string                  `json:"policy_version"`
	Command               LocalIntegrationCommand `json:"command"`
	Project               Project                 `json:"project"`
	PlanRevision          int64                   `json:"plan_revision"`
	Candidate             Candidate               `json:"candidate"`
	BatchID               string                  `json:"batch_id"`
	ContractHash          string                  `json:"contract_hash"`
	Status                string                  `json:"status"`
	ResultingOID          string                  `json:"resulting_oid"`
	ObservedOID           string                  `json:"observed_oid"`
	ObservedAt            int64                   `json:"observed_at"`
	CreatedAt             int64                   `json:"created_at"`
}

func (r LocalIntegration) ObservationPending() bool {
	return r.ObservationRequestID != "" && r.ObservationRequestID != r.ObservationConsumedID
}

// LocalIntegrationNotSent is emitted only by an adapter before the ref update.
// Errors after dispatch must remain unknown, including output/recording failures.
type LocalIntegrationNotSent struct{ Cause error }

func (e *LocalIntegrationNotSent) Error() string { return "local integration rejected before dispatch" }
func (e *LocalIntegrationNotSent) Unwrap() error { return e.Cause }
