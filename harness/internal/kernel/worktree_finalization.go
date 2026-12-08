package kernel

import (
	"context"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"path/filepath"
	"slices"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type FinalizationOption func(*FinalizationDriver)

func WithResultPreservation(p ports.ResultPreserver, w ports.WorkspaceRemover) FinalizationOption {
	return func(d *FinalizationDriver) { d.preserver = p; d.workspace = w }
}

type worktreeCleanupPayload struct {
	Request    domain.WorktreePreservation `json:"request"`
	Generation int64                       `json:"generation"`
	Result     domain.PreservedResult      `json:"result"`
	LastError  string                      `json:"last_error"`
}
type worktreeGrant struct {
	effect  domain.Effect
	payload worktreeCleanupPayload
	parent  domain.EffectID
}

func preserveKey(id string) string       { return "preserve_result:" + id }
func removeWorktreeKey(id string) string { return "remove_worktree:" + id }

func (d *FinalizationDriver) advanceWorktree(ctx context.Context, run domain.RunID, r domain.Resource) error {
	if d.preserver == nil || d.workspace == nil {
		return nil
	}
	var spec domain.PreservationSpec
	if r.State == "present" {
		var err error
		spec, err = d.preserver.DescribePreservation(preserveKey(r.ID), r)
		if err != nil {
			return err
		}
		spec.OwnerToken, err = newID()
		if err != nil {
			return err
		}
		if !spec.Valid() || spec.OperationKey != preserveKey(r.ID) {
			return domain.ErrInvalidRequest
		}
	}
	grant, taken, err := d.beginWorktree(ctx, run, r.ID, spec)
	if err != nil || !taken {
		return err
	}
	work, cancel := context.WithDeadline(lifecycle.Detach(ctx), time.UnixMilli(grant.effect.ManagementDeadline))
	result := grant.payload.Result
	if grant.effect.Kind == "preserve_result" {
		result, err = d.preserver.Preserve(work, grant.payload.Request)
	} else {
		err = d.verifyPreservation(work, grant.payload.Request, result)
		if err == nil {
			err = d.workspace.Remove(work, grant.effect.Key, grant.payload.Request.Resource, grant.payload.Request.ExpectedTip)
		}
	}
	cancel()
	return d.finishWorktreeCall(ctx, grant, result, err)
}
func (d *FinalizationDriver) finishWorktreeCall(ctx context.Context, g worktreeGrant, result domain.PreservedResult, callErr error) error {
	record, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	if callErr == nil {
		callErr = d.verifyPreservation(record, g.payload.Request, result)
	}
	return errors.Join(callErr, d.recordWorktree(record, g, result, callErr))
}
func (d *FinalizationDriver) beginWorktree(ctx context.Context, id domain.RunID, resource string, spec domain.PreservationSpec) (worktreeGrant, bool, error) {
	var grant worktreeGrant
	var taken bool
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		// Failed/cancelled results require a separate preservation/disposal decision.
		if run.Status != domain.RunDone {
			return nil
		}
		final, err := tx.ReadFinalization(ctx, id)
		if err != nil {
			return err
		}
		parent, err := tx.ReadEffect(ctx, final.EffectID)
		if err != nil {
			return err
		}
		now := d.service.now().UTC().UnixMilli()
		if parent.State != "executing" || now >= parent.ManagementDeadline {
			return nil
		}
		r, err := tx.ReadResource(ctx, resource)
		if err != nil {
			return err
		}
		if r.OwnerRunID != id {
			return domain.ErrConflict
		}
		var e domain.Effect
		switch r.State {
		case "present":
			e, err = d.prepareWorktreeRetirement(ctx, tx, run, r, parent, spec)
		case "retiring":
			e, err = tx.ReadEffectByKey(ctx, preserveKey(r.ID))
		default:
			return domain.ErrConflict
		}
		if err != nil {
			return err
		}
		var payload worktreeCleanupPayload
		if err := domain.DecodeStrict([]byte(e.Payload), &payload); err != nil {
			return err
		}
		if e.State == "succeeded" {
			e, err = nextWorktreeRemoval(ctx, tx, e, payload, now)
			if err != nil {
				return err
			}
			if err := domain.DecodeStrict([]byte(e.Payload), &payload); err != nil {
				return err
			}
		}
		r, err = tx.ReadResource(ctx, resource)
		if err != nil {
			return err
		}
		if err := matchWorktreeCleanup(e, payload, r); err != nil {
			return err
		}
		if !claimableCleanup(e, now) {
			return nil
		}
		w, err := tx.ReadWorkspace(ctx, r.WorkspaceID)
		if err != nil {
			return err
		}
		if w.Lifecycle != "retiring" || w.OwnerEffectID != parent.ID || w.Generation != payload.Generation {
			return domain.ErrConflict
		}
		previous := e.State
		e.State = "executing"
		e.ExecutionTries++
		e.NextEligibleAt = 0
		if e.ManagementDeadline == 0 {
			e.ManagementDeadline = min(parent.ManagementDeadline, now+30000)
		}
		if err := tx.WriteManagedEffect(ctx, e, previous); err != nil {
			return err
		}
		grant = worktreeGrant{effect: e, payload: payload, parent: parent.ID}
		taken = true
		return nil
	})
	return grant, taken, err
}
func (d *FinalizationDriver) prepareWorktreeRetirement(ctx context.Context, tx ports.StateTx, run domain.Run, r domain.Resource, parent domain.Effect, spec domain.PreservationSpec) (domain.Effect, error) {
	var empty domain.Effect
	request, generation, err := preservationScope(ctx, tx, run, r)
	if err != nil {
		return empty, err
	}
	if !spec.Valid() || spec.OperationKey != preserveKey(r.ID) {
		return empty, domain.ErrInvalidRequest
	}
	if err := tx.RetireWorkspace(ctx, r.WorkspaceID, run.ID, parent.ID, generation); err != nil {
		return empty, err
	}
	r.State = "retiring"
	if err := tx.CASResource(ctx, r, r.Version); err != nil {
		return empty, err
	}
	r.Version++
	request.Resource = r
	request.Spec = spec
	raw, err := domain.EncodeStrict(worktreeCleanupPayload{Request: request, Generation: generation})
	if err != nil {
		return empty, err
	}
	e := domain.Effect{ID: domain.EffectID(preserveKey(r.ID)), RunID: run.ID, Kind: "preserve_result", Key: preserveKey(r.ID), State: "pending", Payload: string(raw), CreatedAt: d.service.now().UTC().UnixMilli()}
	return e, tx.InsertEffect(ctx, e)
}
func preservationScope(ctx context.Context, tx ports.StateTx, run domain.Run, r domain.Resource) (domain.WorktreePreservation, int64, error) {
	var request domain.WorktreePreservation
	if r.Kind != "worktree" || r.Ownership != "exclusive" || r.CleanupPhase != "post_run" || !r.Worktree.Valid(run.ID) {
		return request, 0, domain.ErrConflict
	}
	w, err := tx.ReadWorkspace(ctx, r.WorkspaceID)
	if err != nil {
		return request, 0, err
	}
	project, err := tx.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return request, 0, err
	}
	if w.CreatedForRunID != run.ID || w.Mode != "run_worktree" || w.Lifecycle != "active" || w.ProjectID != project.ID || w.RepoID != project.RepoID || w.Path != r.Worktree.Path || project.RepoPath != r.Worktree.RepoPath || project.CommonDir != r.Worktree.CommonDir || r.Worktree.Path != filepath.Join(project.WorkspaceRoot, "trees", string(run.ID)) {
		return request, 0, domain.ErrConflict
	}
	steps, err := tx.ReadSteps(ctx, run.ID, run.PlanRevision)
	if err != nil {
		return request, 0, err
	}
	objects := []string{r.Worktree.BaseOID}
	for _, step := range steps {
		if step.Spec.WorkspaceID != w.ID || !step.Spec.Mutable {
			continue
		}
		if step.Status != domain.StepAccepted {
			return request, 0, domain.ErrConflict
		}
		candidate, err := tx.ReadCandidate(ctx, step.ID)
		if err != nil {
			return request, 0, err
		}
		if candidate.PlanRevision != run.PlanRevision || candidate.Target.Kind != domain.TargetCommit || candidate.Target.Commit == nil || candidate.Target.Commit.RepoID != project.RepoID {
			return request, 0, domain.ErrConflict
		}
		request.ExpectedTip = candidate.Target.Commit.OID
		objects = append(objects, request.ExpectedTip)
	}
	if request.ExpectedTip == "" {
		return request, 0, domain.ErrConflict
	}
	history, err := recoveryPreservationObjects(ctx, tx, run, w)
	if err != nil {
		return request, 0, err
	}
	objects = append(objects, history...)
	slices.Sort(objects)
	request.RequiredObjects = slices.Compact(objects)
	return request, w.Generation, nil
}
func nextWorktreeRemoval(ctx context.Context, tx ports.StateTx, preserve domain.Effect, payload worktreeCleanupPayload, now int64) (domain.Effect, error) {
	if !payload.Result.Bundle.Valid() || !payload.Result.Manifest.Valid() {
		return domain.Effect{}, domain.ErrEvidenceUnavailable
	}
	key := removeWorktreeKey(payload.Request.Resource.ID)
	e, err := tx.ReadEffectByKey(ctx, key)
	if !errors.Is(err, domain.ErrNotFound) {
		return e, err
	}
	payload.LastError = ""
	raw, err := domain.EncodeStrict(payload)
	if err != nil {
		return e, err
	}
	e = domain.Effect{ID: domain.EffectID(key), RunID: preserve.RunID, Kind: "remove_worktree", Key: key, State: "pending", Payload: string(raw), CreatedAt: now}
	return e, tx.InsertEffect(ctx, e)
}
func matchWorktreeCleanup(e domain.Effect, p worktreeCleanupPayload, r domain.Resource) error {
	expected := p.Request.Resource
	if (e.Kind != "preserve_result" && e.Kind != "remove_worktree") || e.RunID != r.OwnerRunID || expected.ID != r.ID || expected.OwnerRunID != r.OwnerRunID || expected.WorkspaceID != r.WorkspaceID || expected.Version != r.Version || expected.Worktree != r.Worktree || expected.EffectID != r.EffectID || r.State != "retiring" {
		return domain.ErrConflict
	}
	if (e.Kind == "preserve_result" && e.Key != preserveKey(r.ID)) || (e.Kind == "remove_worktree" && e.Key != removeWorktreeKey(r.ID)) {
		return domain.ErrConflict
	}
	return nil
}
func (d *FinalizationDriver) verifyPreservation(ctx context.Context, r domain.WorktreePreservation, result domain.PreservedResult) error {
	if err := d.service.verifyEvidence(ctx, result.Bundle, result.Manifest); err != nil {
		return err
	}
	raw, err := d.service.evidence.Read(ctx, result.Manifest)
	if err != nil {
		return err
	}
	var m domain.GitArchiveManifest
	if err := domain.DecodeStrict(raw, &m); err != nil {
		return err
	}
	spec := r.Resource.Worktree
	if m.SchemaVersion != "git-archive-v1" || m.Verification != "independent-bare-v1" || m.ResourceID != r.Resource.ID || m.RunID != r.Resource.OwnerRunID || m.WorkspaceID != r.Resource.WorkspaceID || m.RepoPath != spec.RepoPath || m.CommonDir != spec.CommonDir || m.Branch != spec.Branch || m.ExpectedTip != r.ExpectedTip || !slices.Equal(m.RequiredObjects, r.RequiredObjects) || m.Bundle != result.Bundle {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
func (d *FinalizationDriver) recordWorktree(ctx context.Context, g worktreeGrant, result domain.PreservedResult, callErr error) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, g.effect.ID)
		if err != nil {
			return err
		}
		if e.State != "executing" || e.ExecutionTries != g.effect.ExecutionTries || e.Payload != g.effect.Payload {
			return domain.ErrConflict
		}
		r, err := tx.ReadResource(ctx, g.payload.Request.Resource.ID)
		if err != nil {
			return err
		}
		if err := matchWorktreeCleanup(e, g.payload, r); err != nil {
			return err
		}
		payload := g.payload
		if callErr == nil {
			if e.Kind == "preserve_result" {
				for _, ref := range []domain.ArtifactRef{result.Bundle, result.Manifest} {
					if err := tx.PutArtifact(ctx, ref); err != nil {
						return err
					}
				}
				payload.Result = result
			} else if err := tx.MarkWorkspaceRemoved(ctx, r.WorkspaceID, g.parent, payload.Generation); err != nil {
				return err
			}
			e.State = "succeeded"
			e.NextEligibleAt = 0
			payload.LastError = ""
		} else {
			e.State = "failed"
			e.NextEligibleAt = d.service.now().UTC().UnixMilli() + 1000
			payload.LastError = fmt.Sprintf("%.512s", callErr.Error())
		}
		raw, err := domain.EncodeStrict(payload)
		if err != nil {
			return err
		}
		e.Payload = string(raw)
		return tx.WriteManagedEffect(ctx, e, "executing")
	})
}
