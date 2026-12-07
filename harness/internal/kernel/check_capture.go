package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
)

func checkCaptureCleanup(ctx context.Context, tx ports.StateTx, r domain.Resource) (domain.RuntimeCleanup, error) {
	var request domain.RuntimeCleanup
	c := r.Check
	if c == nil || !c.Valid() || r.Ownership != "exclusive" || r.CleanupPhase != "post_run" || r.ID != "check:"+c.OperationKey || string(r.EffectID) != c.OperationKey {
		return request, domain.ErrConflict
	}
	if c.AdvisoryID != "" {
		return advisoryCaptureCleanup(ctx, tx, r)
	}
	b, err := tx.ReadBatch(ctx, c.BatchID)
	if err != nil {
		return request, err
	}
	i := slices.IndexFunc(b.CheckResults, func(result domain.CheckResult) bool { return result.ID == c.CheckID })
	if b.RunID != r.OwnerRunID || i < 0 {
		return request, domain.ErrConflict
	}
	e, err := tx.ReadEffect(ctx, r.EffectID)
	if err != nil {
		return request, err
	}
	if e.Kind != "run_check" || e.RunID != r.OwnerRunID || e.State != "succeeded" {
		return request, domain.ErrConflict
	}
	result := b.CheckResults[i]
	ref, err := tx.ReadArtifact(ctx, result.Output.ID)
	if err != nil {
		return request, err
	}
	if ref != result.Output {
		return request, domain.ErrEvidenceUnavailable
	}
	return domain.RuntimeCleanup{Resource: r, Check: &result, Output: ref}, nil
}

func advisoryCaptureCleanup(ctx context.Context, tx ports.StateTx, r domain.Resource) (domain.RuntimeCleanup, error) {
	var request domain.RuntimeCleanup
	e, err := tx.ReadEffect(ctx, r.EffectID)
	if err != nil {
		return request, err
	}
	p, err := decodeAdvisory(e)
	if err != nil {
		return request, err
	}
	result := p.Receipt.Result
	if e.State != "succeeded" || e.RunID != r.OwnerRunID || result == nil || !result.Advisory || result.ID != r.Check.CheckID {
		return request, domain.ErrConflict
	}
	ref, err := tx.ReadArtifact(ctx, result.Output.ID)
	if err != nil {
		return request, err
	}
	if ref != result.Output {
		return request, domain.ErrEvidenceUnavailable
	}
	return domain.RuntimeCleanup{Resource: r, Check: result, Output: ref}, nil
}

func cleanupAttempt(r domain.Resource) domain.AttemptID {
	if r.Kind == "check_capture" {
		return ""
	}
	if r.Runtime == nil {
		return ""
	}
	return r.Runtime.AttemptID
}
