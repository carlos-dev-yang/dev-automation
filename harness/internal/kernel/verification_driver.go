package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// VerificationDriver sequences durable checks and common evaluator Attempts.
// It neither spawns evaluators nor retries quality failures on its own.
type VerificationDriver struct {
	service   *Service
	checks    *CheckDriver
	inspector ports.TargetInspector
}

func NewVerificationDriver(s *Service, checks *CheckDriver, inspector ports.TargetInspector) *VerificationDriver {
	return &VerificationDriver{service: s, checks: checks, inspector: inspector}
}

func (d *VerificationDriver) Advance(ctx context.Context, id string) error {
	b, err := d.service.store.ReadBatch(ctx, id)
	if err != nil {
		return err
	}
	if b.Status == "finished" {
		return nil
	}
	checkID, state, err := d.nextCheck(ctx, b)
	if err != nil {
		return err
	}
	if checkID != "" {
		if d.checks == nil {
			return domain.ErrUnsupported
		}
		if state == "executing" {
			return d.checks.Recover(ctx, id, checkID)
		}
		return d.checks.Execute(ctx, id, checkID)
	}
	ready, resource, err := d.ready(ctx, b)
	if err != nil || !ready {
		return err
	}
	observed, err := d.observeTarget(ctx, b.Target, resource)
	if err != nil {
		return err
	}
	if !observed.Target.Valid() {
		return domain.ErrEvidenceUnavailable
	}
	outcome, complete := b.CheckOutcome()
	if !complete && !b.SourceChanged {
		return domain.ErrConflict
	}
	if b.Status == "checks" && outcome.Result == domain.Pass && !b.SourceChanged && !observed.Dirty && observed.Target.Equal(b.Target) && len(b.Roles) > 0 {
		_, err := d.service.AllocateEvaluators(ctx, b.ID)
		return err
	}
	_, err = d.service.finishObservedVerification(ctx, b, observed)
	return err
}

func (d *VerificationDriver) ready(ctx context.Context, b domain.EvaluationBatch) (bool, domain.Resource, error) {
	var resource domain.Resource
	ready := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, step, err := activeBatch(ctx, tx, b.ID)
		if err != nil {
			return err
		}
		if current.Version != b.Version || !b.Target.Valid() {
			return domain.ErrConflict
		}
		for _, member := range b.Members {
			a, err := tx.ReadAttempt(ctx, member.AttemptID)
			if err != nil {
				return err
			}
			if a.Status != domain.AttemptExited || !a.CleanupComplete || !member.Report.Valid() {
				return nil
			}
		}
		if b.Target.Kind == domain.TargetArtifact {
			ready = true
			return nil
		}
		w, err := tx.ReadWorkspace(ctx, step.Spec.WorkspaceID)
		if err != nil {
			return err
		}
		resource, err = checkResource(ctx, tx, b, w)
		ready = err == nil
		return err
	})
	return ready, resource, err
}

func (d *VerificationDriver) observeTarget(ctx context.Context, target domain.Target, resource domain.Resource) (domain.TargetObservation, error) {
	if target.Kind == domain.TargetArtifact {
		var ref domain.ArtifactRef
		err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
			var err error
			ref, err = tx.ReadArtifact(ctx, target.Artifact.ID)
			return err
		})
		if err != nil {
			return domain.TargetObservation{}, err
		}
		if ref.Hash != target.Artifact.ContentHash {
			return domain.TargetObservation{}, domain.ErrEvidenceUnavailable
		}
		if err := d.service.verifyEvidence(ctx, ref); err != nil {
			return domain.TargetObservation{}, err
		}
		return domain.TargetObservation{Target: target}, nil
	}
	if d.inspector == nil {
		return domain.TargetObservation{}, domain.ErrUnsupported
	}
	return d.inspector.ObserveTarget(ctx, resource, target.Commit.RepoID)
}

// Recovery outranks array order: a previously issued later check may still own
// a process. Never attempt an earlier pending check before collecting that owner.
func (d *VerificationDriver) nextCheck(ctx context.Context, b domain.EvaluationBatch) (string, string, error) {
	pending, executing := "", ""
	unresolved := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		for _, check := range b.Checks {
			effect, err := tx.ReadEffect(ctx, checkEffectID(b.ID, check.ID))
			if err != nil {
				return err
			}
			switch effect.State {
			case "executing":
				if executing == "" {
					executing = check.ID
				}
			case "pending":
				if pending == "" {
					pending = check.ID
				}
			case "succeeded":
			case "cancelled":
				if !b.SourceChanged {
					unresolved = true
				}
			default:
				unresolved = true
			}
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	if executing != "" {
		return executing, "executing", nil
	}
	if unresolved {
		return "", "", domain.ErrConflict
	}
	return pending, "pending", nil
}
