package domain

import (
	"encoding/hex"
	"path/filepath"
	"strings"
)

func ValidProjectID(id string) bool { return id != "global" && scopeName.MatchString(id) }

type StableViewSpec struct {
	ProjectID  string `json:"project_id"`
	RepoID     string `json:"repo_id"`
	RepoPath   string `json:"repo_path"`
	CommonDir  string `json:"common_dir"`
	Path       string `json:"path"`
	StableRef  string `json:"stable_ref"`
	OID        string `json:"oid"`
	OwnerToken string `json:"owner_token"`
}

func (s StableViewSpec) Valid() bool {
	oid, err := hex.DecodeString(s.OID)
	return ValidProjectID(s.ProjectID) && scopeName.MatchString(s.RepoID) && filepath.IsAbs(s.RepoPath) && filepath.IsAbs(s.CommonDir) && filepath.IsAbs(s.Path) && filepath.Clean(s.Path) == s.Path && s.Path != s.RepoPath && (strings.HasPrefix(s.StableRef, "refs/heads/") || strings.HasPrefix(s.StableRef, "refs/remotes/")) && !strings.ContainsAny(s.StableRef, "\x00\r\n") && err == nil && (len(oid) == 20 || len(oid) == 32) && hex.EncodeToString(oid) == s.OID && s.OwnerToken != "" && !strings.ContainsAny(s.OwnerToken, "\x00\r\n")
}

type StableViewRequest struct {
	Spec         StableViewSpec `json:"spec"`
	PreviousOID  string         `json:"previous_oid"`
	Generation   int64          `json:"generation"`
	OperationKey string         `json:"operation_key"`
}
