package sqlite

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const activationColumns = `t.kind,t.scope,t.generation,a.id,a.hash,a.size,t.actor,t.approval_ref,t.reason,t.created_at`
const activationJoin = ` FROM trust_activations t JOIN artifacts a ON a.id=t.snapshot_id WHERE t.kind=? AND t.scope=?`

func scanActivation(row scanner) (domain.Activation, error) {
	var a domain.Activation
	err := row.Scan(&a.Kind, &a.Scope, &a.Generation, &a.Snapshot.ID, &a.Snapshot.Hash, &a.Snapshot.Size, &a.Actor, &a.ApprovalRef, &a.Reason, &a.CreatedAt)
	return a, mapError(err)
}
func (s *Store) ReadActivation(ctx context.Context, kind, scope string) (domain.Activation, error) {
	return scanActivation(s.db.QueryRowContext(ctx, "SELECT "+activationColumns+activationJoin, kind, scope))
}
func (t *transaction) ReadActivation(ctx context.Context, kind, scope string) (domain.Activation, error) {
	return scanActivation(t.tx.QueryRowContext(ctx, "SELECT "+activationColumns+activationJoin, kind, scope))
}
func (t *transaction) SaveActivation(ctx context.Context, a domain.Activation, expected int64) error {
	if expected == 0 {
		_, err := t.tx.ExecContext(ctx, `INSERT INTO trust_activations(kind,scope,generation,snapshot_id,actor,approval_ref,reason,created_at) VALUES(?,?,?,?,?,?,?,?)`, a.Kind, a.Scope, a.Generation, a.Snapshot.ID, a.Actor, a.ApprovalRef, a.Reason, a.CreatedAt)
		if err != nil {
			return mapError(err)
		}
	} else {
		result, err := t.tx.ExecContext(ctx, `UPDATE trust_activations SET generation=?,snapshot_id=?,actor=?,approval_ref=?,reason=?,created_at=? WHERE kind=? AND scope=? AND generation=?`, a.Generation, a.Snapshot.ID, a.Actor, a.ApprovalRef, a.Reason, a.CreatedAt, a.Kind, a.Scope, expected)
		if err := changed(result, err); err != nil {
			return err
		}
	}
	_, err := t.tx.ExecContext(ctx, `INSERT INTO trust_activation_events(kind,scope,generation,snapshot_id,actor,approval_ref,reason,created_at) VALUES(?,?,?,?,?,?,?,?)`, a.Kind, a.Scope, a.Generation, a.Snapshot.ID, a.Actor, a.ApprovalRef, a.Reason, a.CreatedAt)
	return mapError(err)
}
func (t *transaction) ActiveSources(ctx context.Context, project string) ([]domain.TrustSourceRef, error) {
	result := []domain.TrustSourceRef{}
	for _, kind := range []string{"settings", "skills"} {
		a, err := t.ReadActivation(ctx, kind, project)
		if errors.Is(err, domain.ErrNotFound) {
			a, err = t.ReadActivation(ctx, kind, "global")
		}
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, domain.TrustSourceRef{Kind: a.Kind, Scope: a.Scope, Generation: a.Generation, Snapshot: a.Snapshot})
	}
	return result, nil
}
func (s *Store) ActivationEvents(ctx context.Context, kind, scope string) ([]domain.Activation, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+activationColumns+` FROM trust_activation_events t JOIN artifacts a ON a.id=t.snapshot_id WHERE t.kind=? AND t.scope=? ORDER BY generation`, kind, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Activation{}
	for rows.Next() {
		a, err := scanActivation(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func (t *transaction) ActivationScopes(ctx context.Context) ([]string, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT scope FROM trust_activations UNION SELECT id FROM projects")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
