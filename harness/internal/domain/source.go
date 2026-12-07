package domain

import (
	"encoding/hex"
	"strings"
)

// SourceBinding pins the source used to answer a request. It deliberately does
// not contain a lease generation: reacquisition cannot change the pinned OID.
type SourceBinding struct {
	ProjectID  string `json:"project_id"`
	RepoID     string `json:"repo_id"`
	Ref        string `json:"ref"`
	OID        string `json:"oid"`
	ObservedAt int64  `json:"observed_at"`
}

func (s SourceBinding) Valid() bool {
	oid, err := hex.DecodeString(s.OID)
	return ValidProjectID(s.ProjectID) && scopeName.MatchString(s.RepoID) && (strings.HasPrefix(s.Ref, "refs/heads/") || strings.HasPrefix(s.Ref, "refs/remotes/")) && !strings.ContainsAny(s.Ref, "\x00\r\n") && err == nil && (len(oid) == 20 || len(oid) == 32) && hex.EncodeToString(oid) == s.OID && s.ObservedAt > 0
}
func (s *SourceBinding) Clone() *SourceBinding {
	if s == nil {
		return nil
	}
	copy := *s
	return &copy
}
func (s *SourceBinding) Equal(other *SourceBinding) bool {
	if s == nil || other == nil {
		return s == nil && other == nil
	}
	return *s == *other
}

func (s *SourceBinding) ValidForWorkflow(workflow string) bool {
	return s == nil || (s.Valid() && workflow == "inquiry")
}
