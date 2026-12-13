package localexec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

var runName = regexp.MustCompile("^[a-f0-9]{32}$")

// Only a dedicated, operator-selected checkout may expose its loose Git
// objects. A regular shared repository must keep the workspace-write default.
func (e *Executor) sandboxArgs(r domain.StartRequest) ([]string, error) {
	if !r.Mutable {
		return []string{"-s", "read-only"}, nil
	}
	repo := e.config.IsolatedCommitRepo
	if repo == "" {
		return []string{"-s", "workspace-write"}, nil
	}
	if !ownedTree(r, repo) {
		return nil, domain.ErrUnauthorized
	}
	s := r.Resource.Worktree
	meta := filepath.Join(s.CommonDir, "worktrees", string(r.RunID))
	for name, want := range map[string]string{r.CWD + "/.git": "gitdir: " + meta, meta + "/gitdir": r.CWD + "/.git", meta + "/HEAD": "ref: " + s.Branch} {
		real, err := filepath.EvalSymlinks(name)
		if err != nil || real != name {
			return nil, domain.ErrConflict
		}
		raw, err := os.ReadFile(name)
		if err != nil || string(raw) != want+"\n" {
			return nil, domain.ErrConflict
		}
	}
	return writerProfile(s, meta)
}

func ownedTree(r domain.StartRequest, repo string) bool {
	v := r.Resource
	if v == nil || v.Kind != "worktree" || v.OwnerRunID != r.RunID || v.Ownership != "exclusive" || !runName.MatchString(string(r.RunID)) {
		return false
	}
	s := v.Worktree
	return s.Valid(r.RunID) && s.RepoPath == repo && s.CommonDir == filepath.Join(repo, ".git") && s.Path == r.CWD && filepath.Base(s.Path) == string(r.RunID) && !strings.ContainsAny(repo, "*?[]{}\r\n")
}

func writerProfile(s domain.WorktreeSpec, meta string) ([]string, error) {
	paths := []string{s.CommonDir + "/objects", s.CommonDir + "/" + s.Branch, s.CommonDir + "/" + s.Branch + ".lock", s.CommonDir + "/logs/" + s.Branch}
	for _, f := range []string{"index", "index.lock", "HEAD.lock", "logs/HEAD", "COMMIT_EDITMSG", "AUTO_MERGE.lock"} {
		paths = append(paths, filepath.Join(meta, f))
	}
	rules := []string{`":root"="read"`, `":workspace_roots"="write"`}
	for _, p := range paths {
		if !directPath(s.CommonDir, p) {
			return nil, domain.ErrConflict
		}
		rules = append(rules, fmt.Sprintf(`%q="write"`, p))
	}
	for _, p := range []string{"objects/info", "objects/pack"} {
		rules = append(rules, fmt.Sprintf(`%q="read"`, filepath.Join(s.CommonDir, p)))
	}
	return []string{"-c", `default_permissions="rd_writer"`, "-c", "permissions.rd_writer.filesystem={" + strings.Join(rules, ",") + "}"}, nil
}

func directPath(root, p string) bool {
	for p != root {
		info, err := os.Lstat(p)
		if err == nil && info.Mode()&os.ModeSymlink != 0 || err != nil && !errors.Is(err, os.ErrNotExist) {
			return false
		}
		p = filepath.Dir(p)
	}
	return true
}
