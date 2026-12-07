package kernel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

const advisoryPolicy = "advisory-v1"
const advisoryAttemptLimit = 3

type advisoryPayload struct {
	Receipt    domain.AdvisoryCheck   `json:"receipt"`
	Input      domain.ArtifactRef     `json:"input"`
	Generation int64                  `json:"generation"`
	Spec       domain.CheckSpec       `json:"spec"`
	Resource   domain.Resource        `json:"resource"`
	Anchor     domain.Target          `json:"anchor"`
	Handle     domain.ExecutionHandle `json:"partial_handle"`
}

func advisoryID(attempt domain.AttemptID, command string) domain.EffectID {
	sum := sha256.Sum256([]byte(string(attempt) + ":" + command))
	return domain.EffectID("advisory:" + hex.EncodeToString(sum[:]))
}
func decodeAdvisory(e domain.Effect) (advisoryPayload, error) {
	var p advisoryPayload
	if err := domain.DecodeStrict([]byte(e.Payload), &p); err != nil {
		return p, err
	}
	r := p.Receipt
	if e.Kind != "advisory_check" || r.ID != e.ID || r.RunID != e.RunID || r.AttemptID != e.AttemptID || e.ID != advisoryID(r.AttemptID, r.CommandID) || r.CheckID != p.Spec.ID || r.PolicyVersion != advisoryPolicy {
		return p, domain.ErrConflict
	}
	// Effect state is authoritative, including cancellation without payload rewrites.
	p.Receipt.Status = e.State
	return p, nil
}
func (s *Service) RequestAdvisoryCheck(ctx context.Context, token, project, command, check string) (domain.AdvisoryCheck, error) {
	if token == "" || len(token) > 512 {
		return domain.AdvisoryCheck{}, domain.ErrUnauthorized
	}
	if strings.TrimSpace(command) == "" || len(command) > 256 || strings.TrimSpace(check) == "" || len(check) > 256 {
		return domain.AdvisoryCheck{}, domain.ErrInvalidRequest
	}
	var prepared advisoryPayload
	var existing bool
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		prepared, existing, err = s.advisoryRequest(ctx, tx, token, project, command, check)
		return err
	})
	if err != nil || existing {
		return prepared.Receipt, err
	}
	if s.inputs == nil {
		return domain.AdvisoryCheck{}, domain.ErrUnsupported
	}
	if err := s.inputs.Verify(ctx, prepared.Input); err != nil {
		return domain.AdvisoryCheck{}, err
	}
	var result domain.AdvisoryCheck
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, found, err := s.advisoryRequest(ctx, tx, token, project, command, check)
		if err != nil {
			return err
		}
		if found {
			result = current.Receipt
			return nil
		}
		if !reflect.DeepEqual(prepared, current) {
			return domain.ErrConflict
		}
		if err := checkAdvisoryAllowance(ctx, tx, current.Receipt); err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(current)
		if err != nil {
			return err
		}
		result = current.Receipt
		now := s.now().UTC().UnixMilli()
		if err := tx.InsertEffect(ctx, domain.Effect{ID: result.ID, RunID: result.RunID, AttemptID: result.AttemptID, Kind: "advisory_check", Key: string(result.ID), State: "pending", Payload: string(raw), CreatedAt: now}); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: result.RunID, Kind: "check.advisory_requested", EntityID: string(result.ID), Payload: check, CreatedAt: now})
	})
	if err != nil {
		return domain.AdvisoryCheck{}, err
	}
	return result, nil
}
func (s *Service) advisoryRequest(ctx context.Context, tx ports.StateTx, token, project, command, check string) (advisoryPayload, bool, error) {
	var p advisoryPayload
	a, err := tx.FindAttemptByTokenHash(ctx, tokenHash(token))
	if errors.Is(err, domain.ErrNotFound) {
		return p, false, domain.ErrUnauthorized
	}
	if err != nil {
		return p, false, err
	}
	x, err := readExecution(ctx, tx, a.ID)
	if err != nil {
		return p, false, err
	}
	if project != "" && project != x.run.Request.ProjectID {
		return p, false, domain.ErrUnauthorized
	}
	if a.BatchID != "" || !a.Mutable {
		return p, false, domain.ErrUnsupported
	}
	id := advisoryID(a.ID, command)
	e, err := tx.ReadEffect(ctx, id)
	if err == nil {
		p, err = decodeAdvisory(e)
		if err == nil && (p.Receipt.CommandID != command || p.Receipt.CheckID != check) {
			err = domain.ErrConflict
		}
		return p, true, err
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return p, false, err
	}
	if !s.canSubmit(x, a.PlanRevision, a.Generation) {
		return p, false, domain.ErrConflict
	}
	if err := checkLease(ctx, tx, a); err != nil {
		return p, false, err
	}
	i := slices.IndexFunc(x.step.Spec.Checks, func(spec domain.CheckSpec) bool { return spec.ID == check })
	if i < 0 || !x.step.Spec.Checks[i].Valid() {
		return p, false, domain.ErrUnsupported
	}
	w, err := tx.ReadWorkspace(ctx, a.WorkspaceID)
	if err != nil {
		return p, false, err
	}
	p.Resource, err = ownedWorktree(ctx, tx, x.run, w)
	if err != nil {
		return p, false, err
	}
	p.Input, err = tx.ReadArtifact(ctx, a.InputRef)
	if err != nil {
		return p, false, err
	}
	p.Generation = a.Generation
	p.Spec = x.step.Spec.Checks[i]
	p.Anchor = domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: x.run.Request.RepoID, OID: p.Resource.Worktree.BaseOID}}
	p.Receipt = domain.AdvisoryCheck{ID: id, RunID: a.RunID, AttemptID: a.ID, CommandID: command, CheckID: check, PolicyVersion: advisoryPolicy, Status: "pending"}
	return p, false, nil
}
func checkAdvisoryAllowance(ctx context.Context, tx ports.StateTx, r domain.AdvisoryCheck) error {
	effects, err := tx.EffectsForRun(ctx, r.RunID)
	if err != nil {
		return err
	}
	count := 0
	for _, e := range effects {
		if e.Kind != "advisory_check" {
			continue
		}
		if e.State == "executing" || e.State == "unknown" || e.State == "pending" {
			return domain.ErrConflict
		}
		if e.AttemptID == r.AttemptID {
			count++
		}
	}
	if count >= advisoryAttemptLimit {
		return domain.ErrBudgetExhausted
	}
	return nil
}

func settledAdvisoryChecks(ctx context.Context, tx ports.StateTx, run domain.RunID) error {
	effects, err := tx.EffectsForRun(ctx, run)
	if err != nil {
		return err
	}
	for _, e := range effects {
		if e.Kind == "advisory_check" && (e.State == "pending" || e.State == "executing" || e.State == "unknown") {
			return domain.ErrConflict
		}
	}
	return nil
}
