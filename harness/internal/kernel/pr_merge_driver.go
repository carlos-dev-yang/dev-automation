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

type PRMergeDriver struct {
	service *Service
	session string
}

func NewPRMergeDriver(s *Service) *PRMergeDriver { return &PRMergeDriver{s, rand.Text()} }
func (d *PRMergeDriver) Advance(ctx context.Context, id domain.RunID, recovering bool) error {
	var r domain.PRMergeRecord
	var e domain.Effect
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error { var err error; r, e, err = readPRMerge(ctx, tx, id); return err })
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	pending := r.Status == "pending"
	if pending && recovering {
		return nil
	}
	observeEligible := (r.Status == "executing" || r.Status == "unknown") && (recovering || r.ObservationPending()) && (r.ObservationSession != d.session || r.ObservationPending())
	if !pending && !observeEligible {
		return nil
	}
	if pending {
		r, err = d.prepare(ctx, r)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return d.record(ctx, e, r, "failed", "merge_preflight_rejected")
		}
	}
	e, r, err = d.claim(ctx, e, r, pending)
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 40*time.Second)
	defer cancel()
	if pending {
		if d.service.prMerger == nil {
			return d.record(work, e, r, "unknown", "merger_unavailable")
		}
		// Every post-claim error is uncertain. Never automatically issue a second PUT.
		if err := d.service.prMerger.RequestMerge(work, r.Request()); err != nil {
			return errors.Join(err, d.record(work, e, r, "unknown", "merge_request_unconfirmed"))
		}
	}
	observation, err := d.observe(work, r)
	status, code := "unknown", "merge_unconfirmed"
	if err == nil {
		r.Observation = &observation
		if observation.Merge != nil && observation.Merge.Confirmed() && observation.Merge.Commit.Parents[0] == r.Command.BaseOID {
			status, code = "succeeded", ""
		}
	}
	return errors.Join(err, d.record(work, e, r, status, code))
}
func (d *PRMergeDriver) prepare(ctx context.Context, r domain.PRMergeRecord) (domain.PRMergeRecord, error) {
	accepted, err := d.service.ReadValidatedResult(ctx, r.RunID, r.Actor)
	if err != nil {
		return r, err
	}
	if !reflect.DeepEqual(accepted.Candidate, r.Approval.Candidate) {
		return r, domain.ErrConflict
	}
	c := domain.CheckCoverageCommand(r.Command)
	c.CommandID = "merge-preflight:" + rand.Text()
	coverage, err := d.service.ObserveServerChecks(ctx, r.RunID, r.Actor, c)
	if err != nil {
		return r, err
	}
	r.Coverage = &coverage
	if !coverage.Valid() || !coverage.RequirementsSatisfied || coverage.Server == nil || coverage.Server.Protection.BaselineAssessment == nil || coverage.Server.Protection.BaselineAssessment.Status != "confirmed" || coverage.PRAfter == nil || coverage.PRAfter.Draft {
		return r, domain.ErrConflict
	}
	return r, nil
}
func (d *PRMergeDriver) claim(ctx context.Context, e domain.Effect, r domain.PRMergeRecord, pending bool) (domain.Effect, domain.PRMergeRecord, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readPRMerge(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		if pending {
			allowed, err := d.service.acceptanceAuthority(ctx, tx, current.Approval)
			if err != nil {
				return err
			}
			if !allowed {
				return domain.ErrConflict
			}
			r.Status = "executing"
			e.ExecutionTries++
			e.ManagementDeadline = d.service.now().UnixMilli() + 40000
		} else {
			if current.ObservationSession == d.session && !current.ObservationPending() {
				return domain.ErrConflict
			}
			r.ObservationActive = true
			r.ObservationSession = d.session
			r.ObservationConsumedID = r.ObservationRequestID
		}
		if err := savePRMerge(ctx, tx, e, r, d.service.now().UnixMilli()); err != nil {
			return err
		}
		_, e, err = readPRMerge(ctx, tx, r.RunID)
		return err
	})
	return e, r, err
}
func (d *PRMergeDriver) observe(ctx context.Context, r domain.PRMergeRecord) (domain.PRObservationReceipt, error) {
	run, err := d.service.store.ReadRun(ctx, r.RunID)
	if err != nil {
		return domain.PRObservationReceipt{}, err
	}
	return d.service.ObservePR(ctx, r.RunID, r.Actor, domain.PRObserveCommand{CommandID: "merge-result:" + rand.Text(), ExpectedRunVersion: run.Version, RemoteID: r.Command.RemoteID, Number: r.Approval.Link.PRNumber, Reason: "observe approved merge without another write"})
}
func (d *PRMergeDriver) record(ctx context.Context, e domain.Effect, r domain.PRMergeRecord, status, code string) error {
	save, cancel := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer cancel()
	return d.service.store.Transact(save, func(tx ports.StateTx) error {
		_, stored, err := readPRMerge(save, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		r.Status, r.FailureCode = status, code
		r.ObservationActive = false
		return savePRMerge(save, tx, stored, r, d.service.now().UnixMilli())
	})
}
func (d *PRMergeDriver) settled(ctx context.Context, id domain.RunID) (bool, error) {
	settled := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		r, _, err := readPRMerge(ctx, tx, id)
		if errors.Is(err, domain.ErrNotFound) {
			settled = true
			return nil
		}
		if err != nil {
			return err
		}
		settled = r.Status == "succeeded" || r.Status == "failed" || r.Status == "cancelled"
		return nil
	})
	return settled, err
}
