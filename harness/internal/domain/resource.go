package domain

import (
	"encoding/hex"
	"path/filepath"
	"strings"
)

type WorktreeSpec struct {
	RepoPath   string `json:"repo_path"`
	CommonDir  string `json:"common_dir"`
	Path       string `json:"path"`
	BaseOID    string `json:"base_oid"`
	Branch     string `json:"branch"`
	OwnerToken string `json:"owner_token"`
}

func (s WorktreeSpec) Valid(run RunID) bool {
	oid, err := hex.DecodeString(s.BaseOID)
	return run != "" && filepath.IsAbs(s.RepoPath) && filepath.IsAbs(s.CommonDir) && filepath.IsAbs(s.Path) && filepath.Clean(s.Path) == s.Path && s.Path != s.RepoPath && err == nil && (len(oid) == 20 || len(oid) == 32) && hex.EncodeToString(oid) == s.BaseOID && s.Branch == "refs/heads/codex/"+string(run) && s.OwnerToken != "" && !strings.ContainsAny(s.OwnerToken, "\x00\r\n")
}

type Resource struct {
	Check          *CheckCapture     `json:"check,omitempty"`
	OwnerProjectID string            `json:"owner_project_id,omitempty"`
	StableView     *StableViewRecord `json:"stable_view,omitempty"`
	Runtime        *RuntimeSpec      `json:"runtime,omitempty"`
	ID             string            `json:"id"`
	OwnerRunID     RunID             `json:"owner_run_id"`
	WorkspaceID    WorkspaceID       `json:"workspace_id"`
	EffectID       EffectID          `json:"effect_id"`
	Kind           string            `json:"kind"`
	Ownership      string            `json:"ownership"`
	CleanupPhase   string            `json:"cleanup_phase"`
	State          string            `json:"state"`
	Version        int64             `json:"version"`
	Worktree       WorktreeSpec      `json:"worktree"`
}

type CheckCapture struct {
	AdvisoryID   EffectID `json:"advisory_id,omitempty"`
	BatchID      string   `json:"batch_id"`
	CheckID      string   `json:"check_id"`
	OperationKey string   `json:"operation_key"`
}

func (c CheckCapture) Valid() bool {
	if c.AdvisoryID != "" {
		return c.BatchID == "" && c.CheckID != "" && strings.HasPrefix(string(c.AdvisoryID), "advisory:") && c.OperationKey == string(c.AdvisoryID) && len(c.OperationKey) <= 256
	}
	return c.BatchID != "" && c.CheckID != "" && c.OperationKey == c.BatchID+":"+c.CheckID && len(c.OperationKey) <= 256
}

type RuntimeSpec struct {
	AttemptID    AttemptID `json:"attempt_id"`
	Adapter      string    `json:"adapter"`
	OperationKey string    `json:"operation_key"`
	Path         string    `json:"path"`
	OwnerToken   string    `json:"owner_token"`
}

func (r RuntimeSpec) Valid() bool {
	return r.AttemptID != "" && r.Adapter != "" && r.OperationKey == "attempt:"+string(r.AttemptID) && len(r.OperationKey) <= 256 && filepath.IsAbs(r.Path) && filepath.Clean(r.Path) == r.Path && r.OwnerToken != "" && !strings.ContainsAny(r.OwnerToken, "\x00\r\n")
}
