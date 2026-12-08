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

var errPRCreationLinkConflict = errors.New("PR creation conflicts with existing link")

type PRCreationDriver struct {
	service *Service
	session string
}

func NewPRCreationDriver(s *Service) *PRCreationDriver {
	return &PRCreationDriver{service: s, session: rand.Text()}
}
func (d *PRCreationDriver) Advance(ctx context.Context, id domain.RunID, recovering bool) error {
	var r domain.PRCreation
	var e domain.Effect
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error { var err error; r, e, err = readPRCreation(ctx, tx, id); return err })
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	pending := e.State == "pending"
	if !d.eligible(r, recovering) {
		return nil
	}

	if d.service.prManagement == nil {
		return domain.ErrUnsupported
	}
	if pending {
		accepted, validationErr := d.service.ReadValidatedResult(ctx, id, r.Actor)
		if validationErr != nil || !reflect.DeepEqual(r.Candidate, accepted.Candidate) || r.BatchID != accepted.Verification.ID || r.ContractHash != accepted.Verification.ContractHash {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return d.record(ctx, e, r, "failed", domain.PRCreateResult{}, "validation_unavailable")
		}
		e, r, err = d.claim(ctx, e, r)
	} else {
		e, r, err = d.claimObservation(ctx, e, r)
	}
	if err != nil {
		return err
	}
	if pending && r.Status != "executing" {
		return nil
	}
	work, cancel := context.WithTimeout(lifecycle.Detach(ctx), 30*time.Second)
	var result domain.PRCreateResult
	if pending {
		result, err = d.service.prManagement.CreateDraft(work, r.DraftRequest())
	} else {
		result, err = d.observe(work, r)
	}
	cancel()
	status, code := "unknown", "pr_creation_unconfirmed"
	var notSent *domain.PRCreateNotSent
	if pending && errors.As(err, &notSent) {
		status, code = "failed", "pr_create_not_sent"
	}
	if err == nil && creationObservationMatches(r, result.Observation) {
		status, code = "succeeded", ""
	}
	save, done := context.WithTimeout(lifecycle.Detach(ctx), 5*time.Second)
	defer done()
	recordErr := d.record(save, e, r, status, result, code)
	if !pending {
		return recordErr
	}
	return errors.Join(err, recordErr)
}
func (d *PRCreationDriver) observe(ctx context.Context, r domain.PRCreation) (domain.PRCreateResult, error) {
	result := domain.PRCreateResult{AlreadyExists: r.AlreadyExists}
	if r.Observation != nil {
		o, err := d.service.prManagement.ReadPR(ctx, domain.PRReadRequest{Repository: r.Repository.Registration.Repository, Number: r.Observation.Number})
		if err != nil {
			return result, err
		}
		if o.ID != r.Observation.ID || o.Number != r.Observation.Number {
			return result, domain.ErrConflict
		}
		result.Observation = o
		return result, nil
	}
	o, err := d.service.prManagement.FindPR(ctx, r.DraftRequest().Lookup)
	if err != nil {
		return result, err
	}
	if o != nil {
		result.Observation = *o
	}
	return result, nil
}
func creationObservationMatches(r domain.PRCreation, o domain.PRObservation) bool {
	return o.Valid() && o.Repository == r.Repository.Registration.Repository && o.State == domain.PROpen && o.HeadOID == r.Command.CandidateOID && o.HeadRepositoryID == r.Repository.Registration.Repository.ID && o.HeadRef == r.DraftRequest().Lookup.HeadRef() && o.BaseRef == r.DraftRequest().Lookup.BaseRef
}
func (d *PRCreationDriver) claim(ctx context.Context, e domain.Effect, r domain.PRCreation) (domain.Effect, domain.PRCreation, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readPRCreation(ctx, tx, r.RunID)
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
		repository, err := tx.ReadPRRepository(ctx, r.Project.ID, r.Command.RemoteID)
		if err != nil {
			return err
		}
		if run.Status != domain.RunDone || run.CancelRequested || run.Version != r.Command.ExpectedRunVersion || run.PlanRevision != r.PlanRevision || project != r.Project || repository != r.Repository {
			r = current
			r.Status, r.FailureCode = "failed", "approval_stale"
			return savePRCreation(ctx, tx, e, r, d.service.now().UnixMilli())
		}
		if _, err := tx.ReadPRLink(ctx, r.RunID); err == nil {
			r = current
			r.Status, r.FailureCode = "failed", "pr_already_linked"
			return savePRCreation(ctx, tx, e, r, d.service.now().UnixMilli())
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		r = current
		r.Status = "executing"
		e.ExecutionTries++
		e.ManagementDeadline = d.service.now().UnixMilli() + 30000
		if err := savePRCreation(ctx, tx, e, r, d.service.now().UnixMilli()); err != nil {
			return err
		}
		_, e, err = readPRCreation(ctx, tx, r.RunID)
		return err
	})
	return e, r, err
}
func (d *PRCreationDriver) claimObservation(ctx context.Context, e domain.Effect, r domain.PRCreation) (domain.Effect, domain.PRCreation, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readPRCreation(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload || current.ObservationSession == d.session && !current.ObservationPending() {
			return domain.ErrConflict
		}
		r.ObservationActive = true
		r.ObservationSession = d.session
		r.ObservationConsumedID = r.ObservationRequestID
		raw, err := domain.EncodeStrict(r)
		if err != nil {
			return err
		}
		e.Payload = string(raw)
		if err := tx.WriteManagedEffect(ctx, e, e.State); err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "pr.create_observation_requested", EntityID: string(e.ID), Payload: string(raw), CreatedAt: d.service.now().UnixMilli()})
	})
	return e, r, err
}
func (d *PRCreationDriver) record(ctx context.Context, e domain.Effect, r domain.PRCreation, status string, result domain.PRCreateResult, code string) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readPRCreation(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		current.Status, current.FailureCode = status, code
		current.ObservationActive = false
		if result.Observation.Valid() && result.Observation.Repository == current.Repository.Registration.Repository {
			current.Observation = &result.Observation
			current.AlreadyExists = result.AlreadyExists
		}
		if status == "succeeded" {
			if err := d.recordLinkedObservation(ctx, tx, current); err != nil {
				if !errors.Is(err, errPRCreationLinkConflict) {
					return err
				}
				// Preserve the observed external effect without replacing immutable history
				// or making a conflicting linkage look like accepted success.
				current.Status, current.FailureCode = "unknown", "pr_link_conflict"
			}
		}
		return savePRCreation(ctx, tx, stored, current, d.service.now().UnixMilli())
	})
}
func (d *PRCreationDriver) recordLinkedObservation(ctx context.Context, tx ports.StateTx, r domain.PRCreation) error {
	if r.Observation == nil || !creationObservationMatches(r, *r.Observation) {
		return domain.ErrConflict
	}
	link, err := tx.ReadPRLink(ctx, r.RunID)
	if errors.Is(err, domain.ErrNotFound) {
		link = domain.PRLink{RunID: r.RunID, Actor: r.Actor, Repository: r.Repository, PRID: r.Observation.ID, PRNumber: r.Observation.Number, PlanRevision: r.PlanRevision, Candidate: r.Candidate, BatchID: r.BatchID, ContractHash: r.ContractHash, CreatedAt: d.service.now().UnixMilli()}
		if err := tx.InsertPRLink(ctx, link); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if link.Actor != r.Actor || link.PlanRevision != r.PlanRevision || link.BatchID != r.BatchID || link.ContractHash != r.ContractHash || link.PRID != r.Observation.ID || link.PRNumber != r.Observation.Number || link.Repository != r.Repository || !reflect.DeepEqual(link.Candidate, r.Candidate) {
		return errPRCreationLinkConflict
	}
	receipt := domain.PRObservationReceipt{CreationEffectID: r.EffectID, RunID: r.RunID, Actor: r.Actor, Command: domain.PRObserveCommand{CommandID: r.ReceiptID, ExpectedRunVersion: r.Command.ExpectedRunVersion, RemoteID: r.Command.RemoteID, Number: r.Observation.Number, Reason: "observed approved PR creation"}, Observation: *r.Observation, HeadMatchesCandidate: true, BaseMatchesTarget: true}
	if _, err := tx.InsertPRObservation(ctx, receipt); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "pr.observed", EntityID: r.ReceiptID, Payload: r.Observation.ID, CreatedAt: d.service.now().UnixMilli()})
}
func (d *PRCreationDriver) settled(ctx context.Context, id domain.RunID) (bool, error) {
	settled := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		r, _, err := readPRCreation(ctx, tx, id)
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

func (d *PRCreationDriver) eligible(r domain.PRCreation, recovering bool) bool {
	if r.Status == "pending" {
		return !recovering
	}
	if r.Status != "executing" && r.Status != "unknown" {
		return false
	}
	return (recovering || r.ObservationPending()) && (r.ObservationSession != d.session || r.ObservationPending())
}
