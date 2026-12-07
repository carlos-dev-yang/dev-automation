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
	ID           string       `json:"id"`
	OwnerRunID   RunID        `json:"owner_run_id"`
	WorkspaceID  WorkspaceID  `json:"workspace_id"`
	EffectID     EffectID     `json:"effect_id"`
	Kind         string       `json:"kind"`
	Ownership    string       `json:"ownership"`
	CleanupPhase string       `json:"cleanup_phase"`
	State        string       `json:"state"`
	Version      int64        `json:"version"`
	Worktree     WorktreeSpec `json:"worktree"`
}
