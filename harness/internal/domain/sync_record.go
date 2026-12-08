package domain

import (
	"encoding/hex"
	"net/url"
	"path/filepath"
	"strings"
)

// SyncRemoteRegistration is immutable project configuration, not action authority.
// This initial work-branch capability makes no server-protection claim.
type SyncRemoteRegistration struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Endpoint  string `json:"endpoint"`
	StableRef string `json:"stable_ref"`
}

func (r SyncRemoteRegistration) Valid() bool {
	return scopeName.MatchString(r.ID) && ValidProjectID(r.ProjectID) && ValidSyncEndpoint(r.Endpoint) && strings.HasPrefix(r.StableRef, "refs/heads/") && !strings.ContainsAny(r.StableRef, "\x00\r\n\t")
}

// ValidSyncEndpoint deliberately excludes credentials, aliases and remote helpers.
func ValidSyncEndpoint(endpoint string) bool {
	if endpoint == "" || len(endpoint) > 4096 || strings.ContainsAny(endpoint, "\x00\r\n\t") {
		return false
	}
	if filepath.IsAbs(endpoint) {
		return true
	}
	u, err := url.Parse(endpoint)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.Opaque == ""
}

type SyncRemote struct {
	Registration  SyncRemoteRegistration `json:"registration"`
	Owner         string                 `json:"owner"`
	PolicyVersion string                 `json:"policy_version"`
	CreatedAt     int64                  `json:"created_at"`
}

type SyncCommand struct {
	CommandID          string `json:"command_id"`
	ExpectedRunVersion int64  `json:"expected_run_version"`
	RemoteID           string `json:"remote_id"`
	CandidateOID       string `json:"candidate_oid"`
	Reason             string `json:"reason"`
}

func (c SyncCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || c.ExpectedRunVersion <= 0 || !scopeName.MatchString(c.RemoteID) || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	raw, err := hex.DecodeString(c.CandidateOID)
	if err != nil || (len(raw) != 20 && len(raw) != 32) || hex.EncodeToString(raw) != c.CandidateOID {
		return ErrInvalidRequest
	}
	return nil
}

type SyncRecord struct {
	ObservationActive     bool                 `json:"observation_active,omitempty"`
	ObservationRequestID  string               `json:"observation_request_id,omitempty"`
	ObservationConsumedID string               `json:"observation_consumed_id,omitempty"`
	ObservationSession    string               `json:"observation_session,omitempty"`
	EffectID              EffectID             `json:"effect_id"`
	RunID                 RunID                `json:"run_id"`
	Actor                 string               `json:"actor"`
	Command               SyncCommand          `json:"command"`
	Remote                SyncRemote           `json:"remote"`
	Project               Project              `json:"project"`
	TargetRef             string               `json:"target_ref"`
	PlanRevision          int64                `json:"plan_revision"`
	Candidate             Candidate            `json:"candidate"`
	BatchID               string               `json:"batch_id"`
	ContractHash          string               `json:"contract_hash"`
	Status                string               `json:"status"`
	Observation           RemoteRefObservation `json:"observation"`
	ObservedAt            int64                `json:"observed_at"`
	CreatedAt             int64                `json:"created_at"`
	FailureCode           string               `json:"failure_code,omitempty"`
}

func (r SyncRecord) ObservationPending() bool {
	return r.ObservationRequestID != "" && r.ObservationRequestID != r.ObservationConsumedID
}
