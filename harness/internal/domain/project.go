package domain

import (
	"path/filepath"
	"strings"
)

type ProjectRegistration struct {
	ID            string `json:"id"`
	RepoID        string `json:"repo_id"`
	RepoPath      string `json:"repo_path"`
	StableRef     string `json:"stable_ref"`
	WorkspaceRoot string `json:"workspace_root"`
}

func (r ProjectRegistration) Valid() bool {
	return r.ID != "global" && scopeName.MatchString(r.ID) && scopeName.MatchString(r.RepoID) && filepath.IsAbs(r.RepoPath) && filepath.IsAbs(r.WorkspaceRoot) && (strings.HasPrefix(r.StableRef, "refs/heads/") || strings.HasPrefix(r.StableRef, "refs/remotes/"))
}

type Project struct {
	ID            string `json:"id"`
	Owner         string `json:"owner"`
	RepoID        string `json:"repo_id"`
	RepoPath      string `json:"repo_path"`
	CommonDir     string `json:"common_dir"`
	StableRef     string `json:"stable_ref"`
	WorkspaceRoot string `json:"workspace_root"`
	CreatedAt     int64  `json:"created_at"`
}
