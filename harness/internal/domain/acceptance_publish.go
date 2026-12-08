package domain

import (
	"encoding/hex"
	"fmt"
	"strings"
)

type AcceptancePublishCommand struct {
	CommandID          string `json:"command_id"`
	ExpectedRunVersion int64  `json:"expected_run_version"`
	RemoteID           string `json:"remote_id"`
	CandidateOID       string `json:"candidate_oid"`
	BaseOID            string `json:"base_oid"`
	TestMergeOID       string `json:"test_merge_oid,omitempty"`
	PolicyRevision     int64  `json:"policy_revision"`
	PolicyHash         string `json:"policy_hash"`
	Reason             string `json:"reason"`
}

func (c AcceptancePublishCommand) Validate() error {
	if c.TestMergeOID != "" && (!validPROID(c.TestMergeOID) || c.TestMergeOID == c.CandidateOID || c.TestMergeOID == c.BaseOID) {
		return ErrInvalidRequest
	}
	hash, err := hex.DecodeString(c.PolicyHash)
	if err != nil || len(hash) != 32 || hex.EncodeToString(hash) != c.PolicyHash || c.PolicyRevision <= 0 || c.ExpectedRunVersion <= 0 || !scopeName.MatchString(c.RemoteID) || !validPROID(c.CandidateOID) || !validPROID(c.BaseOID) || strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	return nil
}

// AcceptancePublication records the approved local candidate acceptance write.
// A successful publication is neither current server qualification nor merge.
type AcceptancePublication struct {
	TestMerge             *RemoteCommitObservation         `json:"test_merge,omitempty"`
	EffectID              EffectID                         `json:"effect_id"`
	RunID                 RunID                            `json:"run_id"`
	Actor                 string                           `json:"actor"`
	Command               AcceptancePublishCommand         `json:"command"`
	Policy                IntegrationPolicyRecord          `json:"policy"`
	Link                  PRLink                           `json:"link"`
	Candidate             Candidate                        `json:"candidate"`
	BatchID               string                           `json:"batch_id"`
	ContractHash          string                           `json:"contract_hash"`
	PlanRevision          int64                            `json:"plan_revision"`
	ExternalID            string                           `json:"external_id"`
	Status                string                           `json:"status"`
	FailureCode           string                           `json:"failure_code,omitempty"`
	CreatedAt             int64                            `json:"created_at"`
	PR                    *PRObservation                   `json:"pr,omitempty"`
	Integration           *CandidateIntegrationObservation `json:"integration,omitempty"`
	Result                RemoteCheckPublishResult         `json:"result"`
	ObservationActive     bool                             `json:"observation_active,omitempty"`
	ObservationSession    string                           `json:"observation_session,omitempty"`
	ObservationRequestID  string                           `json:"observation_request_id,omitempty"`
	ObservationConsumedID string                           `json:"observation_consumed_id,omitempty"`
}

func (r AcceptancePublication) ObservationPending() bool {
	return r.ObservationRequestID != "" && r.ObservationRequestID != r.ObservationConsumedID
}
func (r AcceptancePublication) PublishRequest() RemoteCheckPublishRequest {
	check := r.Policy.Command.Definition.AcceptanceCheck
	if check == nil {
		return RemoteCheckPublishRequest{}
	}
	return RemoteCheckPublishRequest{Repository: r.Link.Repository.Registration.Repository, HeadOID: r.TargetOID(), AppID: check.AppID, Name: check.Name, ExternalID: r.ExternalID, Conclusion: "success", Summary: fmt.Sprintf("Harness candidate acceptance\nRun: %s\nCandidate: %s\nTarget: %s\nBase: %s\nContract: %s\nPolicy: %d/%s\nThis confirms the recorded local candidate evidence and base inclusion; it does not assert server enforcement or merge.", r.RunID, r.Command.CandidateOID, r.TargetOID(), r.Command.BaseOID, r.ContractHash, r.Policy.Revision, r.Policy.Hash)}
}
func (r AcceptancePublication) LookupRequest() RemoteCheckLookupRequest {
	p := r.PublishRequest()
	return RemoteCheckLookupRequest{Repository: p.Repository, HeadOID: p.HeadOID, AppID: p.AppID, Name: p.Name, ExternalID: p.ExternalID}
}

// TargetOID is immutable owner-approved publication scope.
func (r AcceptancePublication) TargetOID() string {
	if r.Command.TestMergeOID != "" {
		return r.Command.TestMergeOID
	}
	return r.Command.CandidateOID
}

// TargetProven permits test-merge acceptance only for the identical validated
// tree and the exact ordered base/head parents. It does not approve a merge.
func (r AcceptancePublication) TargetProven() bool {
	if r.Command.TestMergeOID == "" {
		return true
	}
	t, i := r.TestMerge, r.Integration
	return t != nil && t.Valid() && i != nil && i.Valid() &&
		t.Repository == r.Link.Repository.Registration.Repository && t.OID == r.Command.TestMergeOID &&
		t.TreeOID == i.TreeOID && i.HeadOID == r.Command.CandidateOID && i.BaseOID == r.Command.BaseOID &&
		i.ProjectID == r.Policy.Project.ID && i.RepoID == r.Policy.Project.RepoID &&
		len(t.Parents) == 2 && t.Parents[0] == r.Command.BaseOID && t.Parents[1] == r.Command.CandidateOID
}
