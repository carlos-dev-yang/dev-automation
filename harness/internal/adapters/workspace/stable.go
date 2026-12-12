package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type viewMarker struct {
	Request domain.StableViewRequest `json:"request"`
	Stage   string                   `json:"stage"`
}

func viewName(project string) string {
	sum := sha256.Sum256([]byte(project))
	return hex.EncodeToString(sum[:])
}
func (p *Provider) PathForStableView(project string) (string, error) {
	if !domain.ValidProjectID(project) {
		return "", domain.ErrInvalidRequest
	}
	return domain.StableViewPath(p.path, project), nil
}
func (p *Provider) validateView(r domain.StableViewRequest) error {
	path, err := p.PathForStableView(r.Spec.ProjectID)
	if err != nil {
		return err
	}
	if !r.Spec.Valid() || r.Spec.Path != path || r.Generation <= 0 || r.OperationKey == "" || len(r.OperationKey) > 180 || (r.PreviousOID != "" && !gitadapter.ValidOID(r.PreviousOID)) {
		return domain.ErrInvalidRequest
	}
	resolved, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	if resolved != filepath.Join(p.path, "views") {
		return domain.ErrConflict
	}
	return nil
}
func (p *Provider) PrepareView(ctx context.Context, r domain.StableViewRequest) (result domain.StableViewSpec, resultErr error) {
	mayHaveStarted := false
	defer func() {
		if resultErr != nil && !mayHaveStarted {
			resultErr = errors.Join(domain.ErrPreparationNotStarted, resultErr)
		}
	}()

	if err := p.validateView(r); err != nil {
		return domain.StableViewSpec{}, err
	}
	record, err := p.readViewMarker(r.Spec.ProjectID)
	create := errors.Is(err, os.ErrNotExist)
	if err != nil && !create {
		return domain.StableViewSpec{}, err
	}
	rebuild := false
	if !create {
		if record.Stage != "ready" {
			mayHaveStarted = true
			return domain.StableViewSpec{}, domain.ErrConflict
		}
		if record.Request == r {
			mayHaveStarted = true
			return p.ObserveViewPrepared(ctx, r)
		}
		prior := r.Spec
		prior.OID = r.PreviousOID
		if record.Request.Spec != prior || record.Request.Generation >= r.Generation {
			return domain.StableViewSpec{}, domain.ErrConflict
		}
		if _, err := os.Lstat(prior.Path); errors.Is(err, os.ErrNotExist) {
			// The prior marker is authentic, but the detached checkout may have
			// been retired. Never prune or replace an existing Git registration.
			trees, err := p.git.Worktrees(ctx, prior.RepoPath)
			if err != nil {
				return domain.StableViewSpec{}, err
			}
			for _, tree := range trees {
				if tree.Path == prior.Path {
					return domain.StableViewSpec{}, domain.ErrConflict
				}
			}
			rebuild = true
		} else if _, err := p.InspectView(ctx, prior, record.Request.Generation); err != nil {
			return domain.StableViewSpec{}, err
		}
	} else if r.PreviousOID != "" {
		return domain.StableViewSpec{}, domain.ErrConflict
	}
	if err := p.viewRepository(ctx, r.Spec); err != nil {
		return domain.StableViewSpec{}, err
	}
	if create {
		if _, err := os.Lstat(r.Spec.Path); !errors.Is(err, os.ErrNotExist) {
			return domain.StableViewSpec{}, domain.ErrConflict
		}
	}
	mayHaveStarted = true // A marker write can succeed even when its acknowledgement fails.
	record = viewMarker{Request: r, Stage: "preparing"}
	if err := p.writeViewMarker(r.Spec.ProjectID, record, create); err != nil {
		return domain.StableViewSpec{}, err
	}
	if create || rebuild {
		err = p.git.AddWorktree(ctx, r.OperationKey, r.Spec.RepoPath, r.Spec.Path, r.Spec.OID, true)
	} else {
		err = p.git.RefreshDetached(ctx, r.OperationKey, r.Spec.Path, r.PreviousOID, r.Spec.OID)
	}
	if err != nil {
		return domain.StableViewSpec{}, err
	}
	if err := p.viewSnapshot(ctx, r.Spec); err != nil {
		return domain.StableViewSpec{}, err
	}
	record.Stage = "ready"
	if err := p.writeViewMarker(r.Spec.ProjectID, record, false); err != nil {
		return domain.StableViewSpec{}, err
	}
	return r.Spec, nil
}
func (p *Provider) viewRepositoryIdentity(ctx context.Context, s domain.StableViewSpec) error {
	repo, err := p.git.Snapshot(ctx, s.RepoPath)
	if err != nil {
		return err
	}
	if repo.Path != s.RepoPath || repo.CommonDir != s.CommonDir {
		return domain.ErrConflict
	}
	return nil
}
func (p *Provider) viewRepository(ctx context.Context, s domain.StableViewSpec) error {
	if err := p.viewRepositoryIdentity(ctx, s); err != nil {
		return err
	}
	// The registered stable ref may have advanced since the kernel pinned OID.
	// Verify the named ref is valid, but materialize the pinned commit only.
	if _, err := p.git.ResolveReference(ctx, s.RepoPath, s.StableRef); err != nil {
		return err
	}
	_, err := p.git.ResolveCommit(ctx, s.RepoPath, s.OID)
	return err
}
func (p *Provider) ObserveViewPrepared(ctx context.Context, r domain.StableViewRequest) (domain.StableViewSpec, error) {
	if err := p.validateView(r); err != nil {
		return domain.StableViewSpec{}, err
	}
	marker, err := p.readViewMarker(r.Spec.ProjectID)
	if err != nil {
		return domain.StableViewSpec{}, err
	}
	if marker.Stage != "ready" || marker.Request != r {
		return domain.StableViewSpec{}, domain.ErrConflict
	}
	if err := p.viewSnapshot(ctx, r.Spec); err != nil {
		return domain.StableViewSpec{}, err
	}
	return r.Spec, nil
}
func (p *Provider) InspectView(ctx context.Context, s domain.StableViewSpec, generation int64) (gitadapter.Snapshot, error) {
	snap, err := p.observeViewSource(ctx, s, generation)
	if err == nil && (snap.OID != s.OID || snap.Dirty || len(snap.Ignored) > 0) {
		return snap, domain.ErrConflict
	}
	return snap, err
}

// Execution observation reports dirty/changed OID so collection can preserve
// the failure and block reuse. Preparation still requires the strict snapshot.
func (p *Provider) observeViewSource(ctx context.Context, s domain.StableViewSpec, generation int64) (gitadapter.Snapshot, error) {
	path, err := p.PathForStableView(s.ProjectID)
	if err != nil {
		return gitadapter.Snapshot{}, err
	}
	if !s.Valid() || s.Path != path {
		return gitadapter.Snapshot{}, domain.ErrConflict
	}
	marker, err := p.readViewMarker(s.ProjectID)
	if err != nil {
		return gitadapter.Snapshot{}, err
	}
	if marker.Stage != "ready" || marker.Request.Spec != s || marker.Request.Generation != generation {
		return gitadapter.Snapshot{}, domain.ErrConflict
	}
	return p.observeViewSnapshot(ctx, s)
}
func (p *Provider) viewSnapshot(ctx context.Context, s domain.StableViewSpec) error {
	snap, err := p.observeViewSnapshot(ctx, s)
	if err == nil && (snap.OID != s.OID || snap.Dirty || len(snap.Ignored) > 0) {
		return domain.ErrConflict
	}
	return err
}
func (p *Provider) observeViewSnapshot(ctx context.Context, s domain.StableViewSpec) (gitadapter.Snapshot, error) {
	snap, err := p.git.Snapshot(ctx, s.Path)
	if err != nil {
		return snap, err
	}
	if snap.Path != s.Path || snap.CommonDir != s.CommonDir || snap.Branch != "" {
		return snap, domain.ErrConflict
	}
	trees, err := p.git.Worktrees(ctx, s.RepoPath)
	if err != nil {
		return snap, err
	}
	for _, tree := range trees {
		if tree.Path == s.Path && tree.OID == snap.OID && tree.Detached && !tree.Locked && !tree.Prunable {
			return snap, nil
		}
	}
	return snap, domain.ErrConflict
}
func (p *Provider) readViewMarker(project string) (viewMarker, error) {
	var record viewMarker
	file, err := p.root.Open("view-markers/" + viewName(project) + ".json")
	if err != nil {
		return record, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err = errors.Join(err, file.Close()); err != nil {
		return record, err
	}
	err = domain.DecodeStrict(raw, &record)
	return record, err
}
func (p *Provider) writeViewMarker(project string, r viewMarker, create bool) error {
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	return p.writeStateMarker("view-markers/"+viewName(project)+".json", raw, create)
}

// ObserveViewUnstarted is recovery for a positive preflight rejection, not an
// inference from missing files after an unknown checkout. It performs no writes.
func (p *Provider) ObserveViewUnstarted(ctx context.Context, r domain.StableViewRequest) error {
	if err := p.validateView(r); err != nil {
		return err
	}
	marker, err := p.readViewMarker(r.Spec.ProjectID)
	if errors.Is(err, os.ErrNotExist) && r.PreviousOID == "" {
		if _, err := os.Lstat(r.Spec.Path); !errors.Is(err, os.ErrNotExist) {
			return domain.ErrConflict
		}
		return p.viewRepositoryIdentity(ctx, r.Spec)
	}
	if err != nil {
		return err
	}
	prior := r.Spec
	prior.OID = r.PreviousOID
	if marker.Stage != "ready" || marker.Request.Spec != prior || marker.Request.Generation >= r.Generation {
		return domain.ErrConflict
	}
	_, err = p.InspectView(ctx, prior, marker.Request.Generation)
	return err
}
