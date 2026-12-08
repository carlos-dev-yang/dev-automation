package domain

import (
	"strings"
	"unicode/utf8"
)

// RemoteCheckPublishRequest is a fixed provider write, not an acceptance
// decision. The caller must first persist authority and verify the real target,
// contract and evidence. Publishing a status cannot establish those facts.
type RemoteCheckPublishRequest struct {
	Repository PRRepository `json:"repository"`
	HeadOID    string       `json:"head_oid"`
	AppID      int64        `json:"app_id"`
	Name       string       `json:"name"`
	ExternalID string       `json:"external_id"`
	Conclusion string       `json:"conclusion"`
	Summary    string       `json:"summary"`
}

func (r RemoteCheckPublishRequest) Valid() bool {
	return r.Repository.Valid() && validPROID(r.HeadOID) && r.AppID > 0 && validCheckContext(r.Name) && strings.TrimSpace(r.ExternalID) != "" && len(r.ExternalID) <= 4096 && utf8.ValidString(r.ExternalID) && !strings.ContainsAny(r.ExternalID, "\x00\r\n") && (r.Conclusion == "success" || r.Conclusion == "failure") && strings.TrimSpace(r.Summary) != "" && len(r.Summary) <= 65535 && utf8.ValidString(r.Summary) && !strings.ContainsRune(r.Summary, 0)
}

type RemoteCheckPublishResult struct {
	// CheckID is a response identity hint even if the later provenance read fails.
	// Only Observation carries validated provider facts; neither authorizes merge.
	CheckID     int64                   `json:"check_id"`
	Observation *RemoteCheckObservation `json:"observation,omitempty"`
}
type RemoteCheckNotSent struct{ Cause error }

func (e *RemoteCheckNotSent) Error() string { return "check publish rejected before dispatch" }
func (e *RemoteCheckNotSent) Unwrap() error { return e.Cause }
