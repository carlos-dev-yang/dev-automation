// Package workspace observes owned worktrees. It does not own Run state or decide
// whether a result may be discarded; those decisions stay in the kernel.
package workspace

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

var runName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type Provider struct {
	root *os.Root
	path string
	git  *gitadapter.Client
}
type marker struct {
	Device           string              `json:"device,omitempty"`
	Inode            uint64              `json:"inode,omitempty"`
	Disposition      *domain.Checkpoint  `json:"disposition,omitempty"`
	BranchRemovalKey string              `json:"branch_removal_key,omitempty"`
	RetirementTip    string              `json:"retirement_tip,omitempty"`
	ResourceID       string              `json:"resource_id"`
	Spec             domain.WorktreeSpec `json:"spec"`
	Stage            string              `json:"stage"`
}

func Open(path string, git *gitadapter.Client) (*Provider, error) {
	if !filepath.IsAbs(path) || git == nil {
		return nil, domain.ErrInvalidRequest
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(canonical)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{"markers", "trees", "views", "view-markers"} {
		if err := root.MkdirAll(dir, 0700); err != nil {
			return nil, errors.Join(err, root.Close())
		}
	}
	return &Provider{root: root, path: canonical, git: git}, nil
}
func (p *Provider) Close() error { return p.root.Close() }
func (p *Provider) PathForRun(id domain.RunID) (string, error) {
	if !runName.MatchString(string(id)) {
		return "", domain.ErrInvalidRequest
	}
	return filepath.Join(p.path, "trees", string(id)), nil
}
func (p *Provider) validate(r domain.Resource) error {
	path, err := p.PathForRun(r.OwnerRunID)
	if err != nil {
		return err
	}
	if r.Kind != "worktree" || r.Ownership != "exclusive" || r.CleanupPhase != "post_run" || r.ID == "" || !r.Worktree.Valid(r.OwnerRunID) || path != r.Worktree.Path {
		return domain.ErrInvalidRequest
	}
	// A moved/symlinked trees directory is not the managed canonical location.
	trees, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	if trees != filepath.Join(p.path, "trees") {
		return domain.ErrConflict
	}
	return nil
}
func (p *Provider) Create(ctx context.Context, r domain.Resource) (domain.WorktreeSpec, error) {
	if err := p.validate(r); err != nil {
		return domain.WorktreeSpec{}, err
	}
	if r.State != "creating" {
		return domain.WorktreeSpec{}, domain.ErrConflict
	}
	name := string(r.OwnerRunID)
	existing, err := p.readMarker(name)
	if err == nil {
		if existing.ResourceID != r.ID || existing.Spec != r.Worktree || existing.Stage != "ready" {
			return domain.WorktreeSpec{}, domain.ErrConflict
		}
		if err := p.verifyCreated(ctx, r); err != nil {
			return domain.WorktreeSpec{}, err
		}
		return r.Worktree, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return domain.WorktreeSpec{}, err
	}
	repo, err := p.git.Snapshot(ctx, r.Worktree.RepoPath)
	if err != nil {
		return domain.WorktreeSpec{}, err
	}
	if repo.CommonDir != r.Worktree.CommonDir || repo.Path != r.Worktree.RepoPath {
		return domain.WorktreeSpec{}, domain.ErrConflict
	}
	if _, err := p.git.ResolveCommit(ctx, repo.Path, r.Worktree.BaseOID); err != nil {
		return domain.WorktreeSpec{}, err
	}
	record := marker{ResourceID: r.ID, Spec: r.Worktree, Stage: "branch_pending"}
	if err := p.writeMarker(name, record, true); err != nil {
		return domain.WorktreeSpec{}, err
	}
	if err := p.git.CreateRef(ctx, string(r.EffectID)+":branch", repo.Path, r.Worktree.Branch, r.Worktree.BaseOID); err != nil {
		return domain.WorktreeSpec{}, err
	}
	record.Stage = "tree_pending"
	if err := p.writeMarker(name, record, false); err != nil {
		return domain.WorktreeSpec{}, err
	}
	if err := p.git.AddWorktree(ctx, string(r.EffectID)+":tree", repo.Path, r.Worktree.Path, r.Worktree.Branch, false); err != nil {
		return domain.WorktreeSpec{}, err
	}
	if err := p.verifyCreated(ctx, r); err != nil {
		return domain.WorktreeSpec{}, err
	}
	record.Device, record.Inode, err = treeIdentity(r.Worktree.Path)
	if err != nil {
		return domain.WorktreeSpec{}, err
	}
	record.Stage = "ready"
	if err := p.writeMarker(name, record, false); err != nil {
		return domain.WorktreeSpec{}, err
	}
	return r.Worktree, nil
}
func (p *Provider) Inspect(ctx context.Context, r domain.Resource) (gitadapter.Snapshot, error) {
	if r.Kind == "stable_view" {
		if r.StableView == nil || r.OwnerRunID != "" || r.OwnerProjectID != r.StableView.Spec.ProjectID || r.State != "present" || r.Ownership != "shared" {
			return gitadapter.Snapshot{}, domain.ErrUnauthorized
		}
		return p.observeViewSource(ctx, r.StableView.Spec, r.StableView.Generation)
	}
	if err := p.validate(r); err != nil {
		return gitadapter.Snapshot{}, err
	}
	record, err := p.readMarker(string(r.OwnerRunID))
	if err != nil {
		return gitadapter.Snapshot{}, err
	}
	if record.ResourceID != r.ID || record.Spec != r.Worktree || record.Stage != "ready" {
		return gitadapter.Snapshot{}, domain.ErrConflict
	}
	return p.ownedSnapshot(ctx, r)
}
func (p *Provider) verifyCreated(ctx context.Context, r domain.Resource) error {
	snapshot, err := p.ownedSnapshot(ctx, r)
	if err != nil {
		return err
	}
	if snapshot.Dirty || len(snapshot.Ignored) > 0 || snapshot.OID != r.Worktree.BaseOID {
		return domain.ErrConflict
	}
	return nil
}
func (p *Provider) ownedSnapshot(ctx context.Context, r domain.Resource) (gitadapter.Snapshot, error) {
	snapshot, err := p.git.Snapshot(ctx, r.Worktree.Path)
	if err != nil {
		return snapshot, err
	}
	if snapshot.Path != r.Worktree.Path || snapshot.CommonDir != r.Worktree.CommonDir || snapshot.Branch != r.Worktree.Branch {
		return snapshot, domain.ErrConflict
	}
	trees, err := p.git.Worktrees(ctx, r.Worktree.RepoPath)
	if err != nil {
		return snapshot, err
	}
	for _, tree := range trees {
		if tree.Path == snapshot.Path && tree.Branch == snapshot.Branch && !tree.Prunable && !tree.Locked {
			return snapshot, nil
		}
	}
	return snapshot, domain.ErrConflict
}
func (p *Provider) readMarker(name string) (marker, error) {
	var record marker
	file, err := p.root.Open("markers/" + name + ".json")
	if err != nil {
		return record, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil {
		return record, err
	}
	err = domain.DecodeStrict(data, &record)
	return record, err
}
func (p *Provider) writeMarker(name string, record marker, create bool) error {
	data, err := domain.EncodeStrict(record)
	if err != nil {
		return err
	}
	return p.writeStateMarker("markers/"+name+".json", data, create)
}
func (p *Provider) writeStateMarker(name string, data []byte, create bool) error {
	path := name
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if !create {
		path += ".next"
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	file, err := p.root.OpenFile(path, flags, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	if !create {
		if err := p.root.Rename(path, name); err != nil {
			return err
		}
	}
	dir, err := p.root.Open(filepath.Dir(name))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

// ObserveCreated requires a completed durable marker and matching Git registration;
// an existing directory or branch alone is never adopted after a partial failure.
func (p *Provider) ObserveCreated(ctx context.Context, r domain.Resource) (domain.WorktreeSpec, error) {
	if _, err := p.Inspect(ctx, r); err != nil {
		return domain.WorktreeSpec{}, err
	}
	if err := p.verifyCreated(ctx, r); err != nil {
		return domain.WorktreeSpec{}, err
	}
	return r.Worktree, nil
}
