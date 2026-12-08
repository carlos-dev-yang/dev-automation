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

type SyncDriver struct {
	service            *Service
	git                ports.GitSync
	observationSession string
}

func NewSyncDriver(s *Service, git ports.GitSync) *SyncDriver {
	return &SyncDriver{s, git, rand.Text()}
}

// Advance has one dispatch opportunity. Unknown/executing effects are only read
// during singleton recovery or on an explicit read permit. Ordinary polling
// never grants more reads or repeats a write.
func (d *SyncDriver) Advance(ctx context.Context, id domain.RunID, recovering bool) error {
	var r domain.SyncRecord
	var e domain.Effect
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		r, e, err = readSync(ctx, tx, id)
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	pending := e.State == "pending"
	if !d.shouldAdvance(e, r, recovering) {
		return nil
	}
	if d.git == nil {
		return domain.ErrUnsupported
	}
	if !pending {
		e, r, err = d.claimObservation(ctx, e, r)
		if err != nil {
			return err
		}
	}
	if pending {
		if err := d.validate(ctx, r); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.Join(err, d.record(ctx, e, r, "failed", domain.RemoteRefObservation{}, "validation_unavailable", false))
		}
		e, r, err = d.claim(ctx, e, r)
		if err != nil {
			return err
		}
		if r.Status != "executing" {
			return nil
		}
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 30*time.Second)
	var observed domain.RemoteRefObservation
	if pending {
		observed, err = d.git.SyncCommit(work, r)
	} else {
		observed, err = d.git.ObserveSync(work, r)
	}
	cancel()
	observedOK := err == nil || (observed.Exists && observed.OID != "")
	status, code := "unknown", "sync_unconfirmed"
	var notSent *domain.SyncNotSent
	if pending && errors.As(err, &notSent) {
		status, code = "failed", "sync_not_sent"
	}
	if err == nil && observed.Exists && observed.OID == r.Command.CandidateOID {
		status, code = "succeeded", ""
	}
	if err == nil && status != "succeeded" {
		err = domain.ErrConflict
	}
	save, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer done()
	recordErr := d.record(save, e, r, status, observed, code, observedOK)
	if !pending {
		return recordErr // an ambiguous observation is a wait, not a retry loop
	}
	return errors.Join(err, recordErr)
}

// An explicit permit extends the finite read budget, never the write budget.
func (d *SyncDriver) shouldAdvance(e domain.Effect, r domain.SyncRecord, recovering bool) bool {
	if e.State == "pending" {
		return !recovering
	}
	return (e.State == "unknown" || e.State == "executing") &&
		(recovering || r.ObservationPending()) &&
		(r.ObservationSession != d.observationSession || r.ObservationPending())
}

// The durable marker precedes external observation. A later finalization error
// or failed result transaction must not repeat network work in this lifetime.
// This is a read budget, not another source of execution authority.
func (d *SyncDriver) claimObservation(ctx context.Context, e domain.Effect, r domain.SyncRecord) (domain.Effect, domain.SyncRecord, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readSync(ctx, tx, r.RunID)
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
		return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "sync.observation_requested", EntityID: string(e.ID), Payload: string(raw), CreatedAt: d.service.now().UTC().UnixMilli()})
	})
	return e, r, err
}
func (d *SyncDriver) validate(ctx context.Context, r domain.SyncRecord) error {
	accepted, err := d.service.ReadValidatedResult(ctx, r.RunID, r.Actor)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(r.Candidate, accepted.Candidate) || r.BatchID != accepted.Verification.ID || r.ContractHash != accepted.Verification.ContractHash {
		return domain.ErrConflict
	}
	return nil
}
func (d *SyncDriver) claim(ctx context.Context, e domain.Effect, r domain.SyncRecord) (domain.Effect, domain.SyncRecord, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readSync(ctx, tx, r.RunID)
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
		project, err := tx.ReadProject(ctx, r.Project.ID)
		if err != nil {
			return err
		}
		remote, err := tx.ReadSyncRemote(ctx, r.Project.ID, r.Command.RemoteID)
		if err != nil {
			return err
		}
		if run.Status != domain.RunDone || run.CancelRequested || run.Version != r.Command.ExpectedRunVersion || run.PlanRevision != r.PlanRevision || project != r.Project || remote != r.Remote {
			r = current
			r.Status, r.FailureCode = "failed", "approval_stale"
			return saveSync(ctx, tx, e, r, d.service.now().UTC().UnixMilli())
		}
		r = current
		r.Status = "executing"
		e.ExecutionTries++
		e.ManagementDeadline = d.service.now().UTC().UnixMilli() + 30000
		if err := saveSync(ctx, tx, e, r, d.service.now().UTC().UnixMilli()); err != nil {
			return err
		}
		_, e, err = readSync(ctx, tx, r.RunID)
		return err
	})
	return e, r, err
}
func (d *SyncDriver) record(ctx context.Context, e domain.Effect, r domain.SyncRecord, status string, observation domain.RemoteRefObservation, code string, observed bool) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readSync(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		current.ObservationActive = false
		current.Status, current.FailureCode = status, code
		if observed {
			current.Observation = observation
			current.ObservedAt = d.service.now().UTC().UnixMilli()
		}
		return saveSync(ctx, tx, stored, current, d.service.now().UTC().UnixMilli())
	})
}

func (d *SyncDriver) settled(ctx context.Context, id domain.RunID) (bool, error) {
	settled := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		r, _, err := readSync(ctx, tx, id)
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
