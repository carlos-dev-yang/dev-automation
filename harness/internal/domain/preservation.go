package domain

import "path/filepath"

type PreservationSpec struct {
	OperationKey string `json:"operation_key"`
	Path         string `json:"path"`
	OwnerToken   string `json:"owner_token"`
}

func (s PreservationSpec) Valid() bool {
	return s.OperationKey != "" && len(s.OperationKey) <= 180 && filepath.IsAbs(s.Path) && filepath.Clean(s.Path) == s.Path && s.OwnerToken != ""
}

type WorktreePreservation struct {
	Resource        Resource         `json:"resource"`
	Spec            PreservationSpec `json:"spec"`
	ExpectedTip     string           `json:"expected_tip"`
	RequiredObjects []string         `json:"required_objects"`
}
type PreservedResult struct {
	Bundle   ArtifactRef `json:"bundle"`
	Manifest ArtifactRef `json:"manifest"`
}
type GitArchiveManifest struct {
	SchemaVersion   string      `json:"schema_version"`
	ResourceID      string      `json:"resource_id"`
	RunID           RunID       `json:"run_id"`
	WorkspaceID     WorkspaceID `json:"workspace_id"`
	RepoPath        string      `json:"repo_path"`
	CommonDir       string      `json:"common_dir"`
	Branch          string      `json:"branch"`
	ExpectedTip     string      `json:"expected_tip"`
	RequiredObjects []string    `json:"required_objects"`
	Verification    string      `json:"verification"`
	Bundle          ArtifactRef `json:"bundle"`
}
