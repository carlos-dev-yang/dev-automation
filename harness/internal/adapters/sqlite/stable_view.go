package sqlite

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (t *transaction) CASStableView(ctx context.Context, r domain.Resource, expected int64) error {
	if r.Kind != "stable_view" || r.OwnerRunID != "" || r.StableView == nil || !r.StableView.Spec.Valid() || r.StableView.Spec.ProjectID != r.OwnerProjectID || r.StableView.Generation < 0 {
		return domain.ErrInvalidRequest
	}
	raw, err := domain.EncodeStrict(r.StableView)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(ctx, `UPDATE resources SET state=?,effect_id=?,identity_json=?,version=version+1 WHERE id=? AND version=? AND kind='stable_view' AND owner_project_id=?`, r.State, r.EffectID, string(raw), r.ID, expected, r.OwnerProjectID)
	return changed(result, err)
}
func (t *transaction) ReserveStablePreparation(ctx context.Context, id domain.WorkspaceID, effect domain.EffectID, generation int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='blocked',owner_effect_id=?,generation=generation+1 WHERE id=? AND mode='stable_view' AND lifecycle='active' AND reservation='free' AND generation=?`, effect, id, generation)
	return changed(result, err)
}
func (t *transaction) CompleteStablePreparation(ctx context.Context, id domain.WorkspaceID, effect domain.EffectID, run domain.RunID, generation int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='held',owner_effect_id=NULL,owner_run_id=? WHERE id=? AND mode='stable_view' AND lifecycle='active' AND reservation='blocked' AND owner_effect_id=? AND generation=?`, run, id, effect, generation)
	return changed(result, err)
}
func (t *transaction) ReleaseStableReservations(ctx context.Context, id domain.RunID) error {
	// A budget wait can block a clean view before cancellation. Only the
	// cancelled owner with a collected, read-only attempt in this generation
	// can return it. No effect-owned, dirty or ambiguous view is reusable.
	_, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='held'
 WHERE mode='stable_view' AND lifecycle='active' AND reservation='blocked'
 AND owner_effect_id IS NULL AND owner_run_id=?
 AND EXISTS(SELECT 1 FROM runs WHERE id=workspaces.owner_run_id AND status='cancelled')
 AND EXISTS(SELECT 1 FROM attempts a WHERE a.run_id=workspaces.owner_run_id AND a.workspace_id=workspaces.id AND a.generation=workspaces.generation)
 AND NOT EXISTS(SELECT 1 FROM attempts a WHERE a.workspace_id=workspaces.id AND
 (a.status<>'exited' OR a.cleanup_complete=0 OR a.dirty=1 OR a.mutable=1 OR a.exit_known=0))`, id)
	if err != nil {
		return err
	}
	// Dirty read-only executions keep the shared view blocked for an explicit
	// repair decision. Never reset their source merely to release the reservation.
	_, err = t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='blocked' WHERE mode='stable_view' AND owner_run_id=? AND EXISTS(SELECT 1 FROM attempts a WHERE a.run_id=? AND a.workspace_id=workspaces.id AND a.dirty=1)`, id, id)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='free',owner_run_id=NULL WHERE mode='stable_view' AND reservation='held' AND owner_run_id=? AND NOT EXISTS(SELECT 1 FROM attempts a WHERE a.workspace_id=workspaces.id AND (a.status<>'exited' OR a.cleanup_complete=0))`, id)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='free',owner_effect_id=NULL WHERE mode='stable_view' AND reservation='blocked' AND owner_run_id IS NULL AND owner_effect_id IN(SELECT e.id FROM effects e JOIN resources r ON r.effect_id=e.id WHERE e.run_id=? AND e.kind='prepare_stable_view' AND e.state='cancelled' AND r.kind='stable_view' AND r.state='planned')`, id)
	return err
}

// ReclaimUnissuedStableReservation restores an interrupted preparation lease,
// not a new preparation. No Attempt has ever received this Run/view generation.
// The caller verifies its original successful preparation and pinned source in
// the same transaction; rollback leaves a foreign/changed view untouched.
func (t *transaction) ReclaimUnissuedStableReservation(ctx context.Context, id domain.WorkspaceID, run domain.RunID, generation int64) error {
	result, err := t.tx.ExecContext(ctx, `UPDATE workspaces SET reservation='held',owner_run_id=?
 WHERE id=? AND mode='stable_view' AND lifecycle='active' AND reservation='free'
 AND owner_run_id IS NULL AND owner_effect_id IS NULL AND generation=?
 AND NOT EXISTS(SELECT 1 FROM attempts WHERE run_id=? AND workspace_id=?)`, run, id, generation, run, id)
	return changed(result, err)
}
