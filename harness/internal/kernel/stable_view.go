package kernel

import (
	"context"
	"errors"
	"fmt"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// PrepareStableView accepts a trusted resolver's pinned commit and registered
// project identity. The transport never accepts raw view paths or owner tokens.
func (s *Service) PrepareStableView(ctx context.Context, id domain.RunID, actor string, spec domain.StableViewSpec) (domain.Resource, error) {
	var result domain.Resource
	if !spec.Valid() {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		if run.Status != domain.RunPlanning || run.CancelRequested {
			return domain.ErrConflict
		}
		project, err := tx.ReadProject(ctx, run.Request.ProjectID)
		if err != nil {
			return err
		}
		if spec.ProjectID != project.ID || spec.RepoID != project.RepoID || run.Request.RepoID != project.RepoID || spec.RepoPath != project.RepoPath || spec.CommonDir != project.CommonDir || spec.StableRef != project.StableRef || spec.Path != domain.StableViewPath(project.WorkspaceRoot, project.ID) {
			return domain.ErrUnauthorized
		}
		key := fmt.Sprintf("prepare-stable:%s:%d", id, run.PlanRevision)
		previous, err := tx.ReadEffectByKey(ctx, key)
		if err == nil {
			result, err = tx.ResourceForEffect(ctx, previous.ID)
			return err
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		resourceID := "stable:" + project.ID
		resource, err := tx.ReadResource(ctx, resourceID)
		create := errors.Is(err, domain.ErrNotFound)
		if err != nil && !create {
			return err
		}
		generation := int64(1)
		previousOID := ""
		if create {
			resource = domain.Resource{ID: resourceID, OwnerProjectID: project.ID, WorkspaceID: domain.WorkspaceID(resourceID), Kind: "stable_view", Ownership: "shared", CleanupPhase: "project", State: "planned", Version: 1, StableView: &domain.StableViewRecord{Spec: spec}}
			w := domain.Workspace{ID: resource.WorkspaceID, ProjectID: project.ID, RepoID: project.RepoID, Path: spec.Path, Mode: "stable_view", Lifecycle: "active", Reservation: "blocked", OwnerEffectID: domain.EffectID(key), Generation: generation}
			if err := tx.InsertWorkspace(ctx, w); err != nil {
				return err
			}
		} else {
			generation, previousOID, err = reserveExistingView(ctx, tx, resource, spec, domain.EffectID(key))
			if err != nil {
				return err
			}
		}
		request := domain.StableViewRequest{Spec: spec, PreviousOID: previousOID, Generation: generation, OperationKey: key}
		raw, err := domain.EncodeStrict(request)
		if err != nil {
			return err
		}
		effect := domain.Effect{ID: domain.EffectID(key), RunID: id, Kind: "prepare_stable_view", Key: key, State: "pending", Payload: string(raw), CreatedAt: s.now().UTC().UnixMilli()}
		if err := tx.InsertEffect(ctx, effect); err != nil {
			return err
		}
		resource.EffectID = effect.ID
		resource.State = "planned"
		if create {
			err = tx.InsertResource(ctx, resource)
		} else {
			err = tx.CASStableView(ctx, resource, resource.Version)
			resource.Version++
		}
		result = resource
		return err
	})
	return result, err
}
func reserveExistingView(ctx context.Context, tx ports.StateTx, r domain.Resource, spec domain.StableViewSpec, effect domain.EffectID) (int64, string, error) {
	if r.Kind != "stable_view" || r.StableView == nil || r.OwnerProjectID != spec.ProjectID || (r.State != "present" && r.State != "planned") {
		return 0, "", domain.ErrConflict
	}
	previous := r.StableView.Spec
	expected := spec
	expected.OID = previous.OID
	if previous != expected {
		return 0, "", domain.ErrConflict
	}
	if r.State == "planned" {
		old, err := tx.ReadEffect(ctx, r.EffectID)
		if err != nil {
			return 0, "", err
		}
		if old.State != "cancelled" {
			return 0, "", domain.ErrConflict
		}
	}
	w, err := tx.ReadWorkspace(ctx, r.WorkspaceID)
	if err != nil {
		return 0, "", err
	}
	if w.ProjectID != spec.ProjectID || w.RepoID != spec.RepoID || w.Path != spec.Path {
		return 0, "", domain.ErrConflict
	}
	if err := tx.ReserveStablePreparation(ctx, w.ID, effect, w.Generation); err != nil {
		return 0, "", err
	}
	oid := ""
	if r.StableView.Generation > 0 {
		oid = previous.OID
	}
	return w.Generation + 1, oid, nil
}
func (s *Service) BeginStableViewPreparation(ctx context.Context, id domain.EffectID) (domain.StableViewRequest, error) {
	var request domain.StableViewRequest
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if e.Kind != "prepare_stable_view" || e.State != "pending" {
			return domain.ErrConflict
		}
		run, err := tx.ReadRun(ctx, e.RunID)
		if err != nil {
			return err
		}
		if run.Status != domain.RunPlanning || run.CancelRequested {
			return domain.ErrConflict
		}
		r, err := tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		if r.Kind != "stable_view" || r.State != "planned" || r.OwnerProjectID != run.Request.ProjectID {
			return domain.ErrConflict
		}
		if err := domain.DecodeStrict([]byte(e.Payload), &request); err != nil {
			return err
		}
		w, err := tx.ReadWorkspace(ctx, r.WorkspaceID)
		if err != nil {
			return err
		}
		if w.Reservation != "blocked" || w.OwnerEffectID != e.ID || w.Generation != request.Generation || request.OperationKey != e.Key {
			return domain.ErrConflict
		}
		r.State = "creating"
		if err := tx.CASStableView(ctx, r, r.Version); err != nil {
			return err
		}
		return tx.SetEffectState(ctx, e.ID, "pending", "executing")
	})
	return request, err
}
func (s *Service) RecordStableViewPrepared(ctx context.Context, id domain.EffectID, spec domain.StableViewSpec) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		if e.Kind != "prepare_stable_view" {
			return domain.ErrConflict
		}
		var request domain.StableViewRequest
		if err := domain.DecodeStrict([]byte(e.Payload), &request); err != nil {
			return err
		}
		if spec != request.Spec {
			return domain.ErrConflict
		}
		r, err := tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		if r.Kind != "stable_view" || r.StableView == nil {
			return domain.ErrConflict
		}
		if r.State == "present" && e.State == "succeeded" && r.StableView.Spec == spec && r.StableView.Generation == request.Generation {
			return nil
		}
		if (r.State != "creating" && r.State != "unknown") || (e.State != "executing" && e.State != "unknown") {
			return domain.ErrConflict
		}
		r.State = "present"
		r.StableView = &domain.StableViewRecord{Spec: spec, Generation: request.Generation, ObservedAt: s.now().UTC().UnixMilli()}
		if err := tx.CASStableView(ctx, r, r.Version); err != nil {
			return err
		}
		if err := tx.CompleteStablePreparation(ctx, r.WorkspaceID, e.ID, e.RunID, request.Generation); err != nil {
			return err
		}
		return tx.SetEffectState(ctx, e.ID, e.State, "succeeded")
	})
}

func (s *Service) RecordStableViewUnknown(ctx context.Context, id domain.EffectID) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		r, err := tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		if e.Kind != "prepare_stable_view" || r.Kind != "stable_view" {
			return domain.ErrConflict
		}
		if e.State == "unknown" && r.State == "unknown" {
			return nil
		}
		if e.State != "executing" || r.State != "creating" {
			return domain.ErrConflict
		}
		r.State = "unknown"
		if err := tx.CASStableView(ctx, r, r.Version); err != nil {
			return err
		}
		return tx.SetEffectState(ctx, id, "executing", "unknown")
	})
}

// failed+blocked is reserved for positively unstarted preparations. Keep the
// lease until a read-only recovery confirms the prior space is clean/absent.
func (s *Service) recordStableViewRejected(ctx context.Context, id domain.EffectID, recovered bool) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		e, err := tx.ReadEffect(ctx, id)
		if err != nil {
			return err
		}
		r, err := tx.ResourceForEffect(ctx, id)
		if err != nil {
			return err
		}
		fromEffect, fromResource, toEffect, toResource := "executing", "creating", "failed", "blocked"
		if recovered {
			fromEffect, fromResource, toEffect, toResource = "failed", "blocked", "cancelled", "planned"
		}
		if e.Kind != "prepare_stable_view" || r.Kind != "stable_view" || e.State != fromEffect || r.State != fromResource {
			return domain.ErrConflict
		}
		r.State = toResource
		if err := tx.CASStableView(ctx, r, r.Version); err != nil {
			return err
		}
		return tx.SetEffectState(ctx, id, fromEffect, toEffect)
	})
}
