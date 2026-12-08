package kernel

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type LocalIntegrationDriver struct {
	service            *Service
	local              ports.LocalIntegrator
	observationSession string
}

func NewLocalIntegrationDriver(s *Service, local ports.LocalIntegrator) *LocalIntegrationDriver {
	return &LocalIntegrationDriver{s, local, rand.Text()}
}

// Advance observes the durable intent during recovery; it never repeats a ref update whose
// completion is unknown. Initial support offers one explicit action per Run.
func (d *LocalIntegrationDriver) Advance(ctx context.Context, id domain.RunID, recovering bool) error {
	var record domain.LocalIntegration
	var effect domain.Effect
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		record, effect, err = readLocalIntegration(ctx, tx, id)
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	pending := effect.State == "pending"
	if pending && recovering {
		return nil
	}
	if !pending && ((!recovering && !record.ObservationPending()) || (effect.State != "unknown" && effect.State != "executing")) {
		return nil
	}
	if d.local == nil {
		return domain.ErrUnsupported
	}
	if !pending {
		if record.ObservationSession == d.observationSession && !record.ObservationPending() {
			return nil
		}
		effect, record, err = d.claimObservation(ctx, effect, record)
		if err != nil {
			return err
		}
	}
	if pending {
		if err := d.validate(ctx, record); err != nil {
			return err
		}
		effect, record, err = d.claim(ctx, effect, record)
		if err != nil {
			return err
		}
		if record.Status != "executing" {
			return nil
		}
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 30*time.Second)
	var oid string
	if pending {
		oid, err = d.local.IntegrateLocal(work, record)
	} else {
		oid, err = d.local.ObserveLocalIntegration(work, record)
		// Missing evidence blocks a new success verdict, never retirement of an
		// already dispatched owned operation. Read observation is not a new write.
		if err == nil {
			err = d.validate(work, record)
		}
	}
	cancel()
	status := "unknown"
	var notSent *domain.LocalIntegrationNotSent
	if pending && errors.As(err, &notSent) {
		status = "failed"
	}
	if err == nil && oid == record.Command.CandidateOID {
		status = "succeeded"
	}
	if err == nil && status != "succeeded" {
		err = domain.ErrConflict
	}
	save, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer done()
	recordErr := d.record(save, effect, record, status, oid)
	if !pending {
		return recordErr
	} // A recorded unknown observation is a wait, not a retry loop.
	return errors.Join(err, recordErr)
}

func (d *LocalIntegrationDriver) validate(ctx context.Context, record domain.LocalIntegration) error {
	accepted, err := d.service.ReadValidatedResult(ctx, record.RunID, record.Actor)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(record.Candidate, accepted.Candidate) || record.BatchID != accepted.Verification.ID || record.ContractHash != accepted.Verification.ContractHash {
		return domain.ErrConflict
	}
	return nil
}

func (d *LocalIntegrationDriver) claimObservation(ctx context.Context, e domain.Effect, r domain.LocalIntegration) (domain.Effect, domain.LocalIntegration, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readLocalIntegration(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload || (current.ObservationSession == d.observationSession && !current.ObservationPending()) {
			return domain.ErrConflict
		}
		r.ObservationActive = true
		r.ObservationSession = d.observationSession
		r.ObservationConsumedID = r.ObservationRequestID
		raw, err := domain.EncodeStrict(r)
		if err != nil {
			return err
		}
		e.Payload = string(raw)
		if err := tx.WriteManagedEffect(ctx, e, e.State); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "integration.local_observation_requested", EntityID: string(e.ID), Payload: string(raw), CreatedAt: d.service.now().UTC().UnixMilli()})
	})
	return e, r, err
}
func (d *LocalIntegrationDriver) claim(ctx context.Context, e domain.Effect, r domain.LocalIntegration) (domain.Effect, domain.LocalIntegration, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readLocalIntegration(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != "pending" || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		run, err := tx.ReadRun(ctx, r.RunID)
		if err != nil {
			return err
		}
		if run.Status != domain.RunDone || run.CancelRequested || run.Version != r.Command.ExpectedRunVersion || run.PlanRevision != r.PlanRevision {
			r = current
			return d.rejectStaleClaim(ctx, tx, e, &r)
		}
		project, err := tx.ReadProject(ctx, r.Project.ID)
		if err != nil {
			return err
		}
		if project != r.Project {
			r = current
			return d.rejectStaleClaim(ctx, tx, e, &r)
		}
		r = current
		r.Status = "executing"
		raw, err := domain.EncodeStrict(r)
		if err != nil {
			return err
		}
		e.State = "executing"
		e.Payload = string(raw)
		e.ExecutionTries++
		e.ManagementDeadline = d.service.now().UTC().UnixMilli() + 30000
		return tx.WriteManagedEffect(ctx, e, "pending")
	})
	return e, r, err
}

func (d *LocalIntegrationDriver) rejectStaleClaim(ctx context.Context, tx ports.StateTx, e domain.Effect, r *domain.LocalIntegration) error {
	r.Status, r.FailureCode = "failed", "approval_stale"
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	e.State, e.Payload = "failed", string(raw)
	if err := tx.WriteManagedEffect(ctx, e, "pending"); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "integration.local_failed", EntityID: string(e.ID), Payload: string(raw), CreatedAt: d.service.now().UTC().UnixMilli()})
}
func (d *LocalIntegrationDriver) record(ctx context.Context, e domain.Effect, r domain.LocalIntegration, status, oid string) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readLocalIntegration(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		current.ObservationActive = false
		current.Status = status
		current.ObservedOID = oid
		current.ObservedAt = d.service.now().UTC().UnixMilli()
		if status == "succeeded" {
			current.ResultingOID = oid
		}
		raw, err := domain.EncodeStrict(current)
		if err != nil {
			return err
		}
		stored.State = status
		stored.Payload = string(raw)
		if err := tx.WriteManagedEffect(ctx, stored, e.State); err != nil {
			return err
		}
		if status == "succeeded" {
			if err := scheduleIntegrationFinalization(ctx, tx, r.RunID, current.ObservedAt); err != nil {
				return err
			}
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "integration.local_" + status, EntityID: string(e.ID), Payload: string(raw), CreatedAt: current.ObservedAt})
	})
}

func (d *LocalIntegrationDriver) settled(ctx context.Context, id domain.RunID) (bool, error) {
	settled := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		r, _, err := readLocalIntegration(ctx, tx, id)
		if errors.Is(err, domain.ErrNotFound) {
			settled = true
			return nil
		}
		if err != nil {
			return err
		}
		settled = r.Status == "succeeded" || r.Status == "cancelled" || r.Status == "failed"
		return nil
	})
	return settled, err
}

func scheduleIntegrationFinalization(ctx context.Context, tx ports.StateTx, id domain.RunID, now int64) error {
	f, err := tx.ReadFinalization(ctx, id)
	if err != nil {
		return err
	}
	if f.Status == "complete" {
		return nil
	}
	parent, err := tx.ReadEffect(ctx, f.EffectID)
	if err != nil {
		return err
	}
	if parent.Kind != "post_run_finalize" || parent.State != "executing" {
		return nil
	}
	parent.ManagementDeadline = max(parent.ManagementDeadline, now+300000)
	if err := tx.WriteManagedEffect(ctx, parent, "executing"); err != nil {
		return err
	}
	f.Status = "running"
	f.Blocker = ""
	f.NextEligibleAt = 0
	return tx.CASFinalization(ctx, f, f.Version)
}
