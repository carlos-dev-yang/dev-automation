package kernel

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type AcceptanceDriver struct {
	service *Service
	session string
}

func NewAcceptanceDriver(s *Service) *AcceptanceDriver { return &AcceptanceDriver{s, rand.Text()} }
func (d *AcceptanceDriver) Advance(ctx context.Context, id domain.RunID, recovering bool) error {
	var r domain.AcceptancePublication
	var e domain.Effect
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error { var err error; r, e, err = readAcceptance(ctx, tx, id); return err })
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !d.eligible(r, recovering) {
		return nil
	}
	if d.service.acceptancePublisher == nil || d.service.integrationInspector == nil {
		return domain.ErrUnsupported
	}
	pending := r.Status == "pending"
	if pending {
		proof, code, validationErr := d.prepare(ctx, r)
		if validationErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return d.record(ctx, e, proof, "failed", domain.RemoteCheckPublishResult{}, code)
		}
		e, r, err = d.claim(ctx, e, proof)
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
	var result domain.RemoteCheckPublishResult
	if pending {
		result, err = d.service.acceptancePublisher.PublishCheck(work, r.PublishRequest())
	} else {
		result, err = d.observe(work, r)
	}
	cancel()
	status, code := "unknown", "acceptance_unconfirmed"
	var notSent *domain.RemoteCheckNotSent
	if pending && errors.As(err, &notSent) {
		status, code = "failed", "acceptance_not_sent"
	}
	if err == nil && acceptancePublicationMatches(r, result) {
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
func (d *AcceptanceDriver) prepare(ctx context.Context, r domain.AcceptancePublication) (domain.AcceptancePublication, string, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		allowed, err := d.service.acceptanceAuthority(ctx, tx, r)
		if err != nil {
			return err
		}
		if !allowed {
			return domain.ErrConflict
		}
		return nil
	})
	if err != nil {
		return r, "approval_stale", err
	}
	accepted, err := d.service.ReadValidatedResult(ctx, r.RunID, r.Actor)
	if err != nil {
		return r, "validation_unavailable", err
	}
	if !reflect.DeepEqual(accepted.Candidate, r.Candidate) || accepted.Verification.ID != r.BatchID || accepted.Verification.ContractHash != r.ContractHash {
		return r, "validation_changed", domain.ErrConflict
	}
	bounded, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	pr, err := d.service.acceptancePublisher.ReadPR(bounded, domain.PRReadRequest{Repository: r.Link.Repository.Registration.Repository, Number: r.Link.PRNumber})
	if err != nil {
		return r, "pr_unavailable", err
	}
	if pr.Valid() {
		r.PR = &pr
	}
	if !acceptancePRMatches(r, pr) {
		return r, "pr_target_changed", domain.ErrConflict
	}
	integration, err := d.service.integrationInspector.InspectCandidateIntegration(bounded, domain.CandidateIntegrationRequest{Project: r.Policy.Project, HeadOID: r.Command.CandidateOID, BaseOID: r.Command.BaseOID})
	if err != nil {
		return r, "integration_required", err
	}
	if integration.Valid() {
		r.Integration = &integration
	}
	if !integration.Valid() || integration.ProjectID != r.Policy.Project.ID || integration.RepoID != r.Policy.Project.RepoID || integration.HeadOID != pr.HeadOID || integration.BaseOID != pr.BaseOID {
		return r, "integration_required", domain.ErrConflict
	}
	r.PR, r.Integration = &pr, &integration
	if r.Command.TestMergeOID != "" {
		if d.service.remoteCommitReader == nil {
			return r, "target_reader_unavailable", domain.ErrUnsupported
		}
		target, err := d.service.remoteCommitReader.ReadCommit(bounded, domain.RemoteCommitRequest{Repository: pr.Repository, OID: r.Command.TestMergeOID})
		if target.Valid() {
			r.TestMerge = &target
		}
		if err != nil || !r.TargetProven() {
			return r, "target_not_proven", domain.ErrConflict
		}
		after, err := d.service.acceptancePublisher.ReadPR(bounded, domain.PRReadRequest{Repository: pr.Repository, Number: pr.Number})
		if err != nil || !acceptancePRMatches(r, after) {
			return r, "pr_target_changed", domain.ErrConflict
		}
		r.PR = &after
	}
	return r, "", nil
}
func acceptancePRMatches(r domain.AcceptancePublication, o domain.PRObservation) bool {
	return (r.Command.TestMergeOID == "" || o.TestMergeOID == r.Command.TestMergeOID) && o.Valid() && o.Repository == r.Link.Repository.Registration.Repository && o.ID == r.Link.PRID && o.Number == r.Link.PRNumber && o.State == domain.PROpen && o.HeadRepositoryID == o.Repository.ID && o.HeadRef == "codex/"+string(r.RunID) && o.HeadOID == r.Command.CandidateOID && o.BaseOID == r.Command.BaseOID && o.BaseRef == strings.TrimPrefix(r.Link.Repository.Remote.Registration.StableRef, "refs/heads/") && o.Mergeability == domain.PRMergePossible
}
func acceptancePublicationMatches(r domain.AcceptancePublication, result domain.RemoteCheckPublishResult) bool {
	o := result.Observation
	p := r.PublishRequest()
	// Suite completion excludes a pending re-request. Its aggregate conclusion
	// can include optional checks and is not the approved check's conclusion.
	return r.TargetProven() && o != nil && o.Valid() && result.CheckID == o.ID && o.Repository == p.Repository && o.AppID == p.AppID && o.Name == p.Name && o.HeadOID == p.HeadOID && o.ExternalID == p.ExternalID && o.Status == "completed" && o.Conclusion == "success" && o.SuiteStatus == "completed"
}
func (d *AcceptanceDriver) claim(ctx context.Context, e domain.Effect, r domain.AcceptancePublication) (domain.Effect, domain.AcceptancePublication, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readAcceptance(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != "pending" || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		allowed, err := d.service.acceptanceAuthority(ctx, tx, current)
		if err != nil {
			return err
		}
		if !allowed {
			// Keep the immutable approval, but retain the preflight facts that
			// explain why this write was rejected after observation.
			current.PR, current.Integration, current.TestMerge = r.PR, r.Integration, r.TestMerge
			r = current
			r.Status, r.FailureCode = "failed", "approval_stale"
			return saveAcceptance(ctx, tx, e, r, d.service.now().UnixMilli())
		}
		if r.PR == nil || r.Integration == nil || !acceptancePRMatches(r, *r.PR) || !r.Integration.Valid() || !r.TargetProven() {
			return domain.ErrConflict
		}
		r.Status = "executing"
		e.ExecutionTries++
		e.ManagementDeadline = d.service.now().UnixMilli() + 30000
		if err := saveAcceptance(ctx, tx, e, r, d.service.now().UnixMilli()); err != nil {
			return err
		}
		_, e, err = readAcceptance(ctx, tx, r.RunID)
		return err
	})
	return e, r, err
}
func (d *AcceptanceDriver) observe(ctx context.Context, r domain.AcceptancePublication) (domain.RemoteCheckPublishResult, error) {
	if r.Result.CheckID > 0 {
		o, err := d.service.acceptancePublisher.ReadCheck(ctx, domain.RemoteCheckRequest{Repository: r.Link.Repository.Registration.Repository, ID: r.Result.CheckID})
		if err != nil {
			return r.Result, err
		}
		if o.ID != r.Result.CheckID {
			return r.Result, domain.ErrConflict
		}
		return domain.RemoteCheckPublishResult{CheckID: o.ID, Observation: &o}, nil
	}
	o, err := d.service.acceptancePublisher.FindCheck(ctx, r.LookupRequest())
	if err != nil || o == nil {
		return domain.RemoteCheckPublishResult{}, err
	}
	return domain.RemoteCheckPublishResult{CheckID: o.ID, Observation: o}, nil
}
func (d *AcceptanceDriver) eligible(r domain.AcceptancePublication, recovering bool) bool {
	if r.Status == "pending" {
		return !recovering
	}
	return (r.Status == "executing" || r.Status == "unknown") && (recovering || r.ObservationPending()) && (r.ObservationSession != d.session || r.ObservationPending())
}
func (d *AcceptanceDriver) claimObservation(ctx context.Context, e domain.Effect, r domain.AcceptancePublication) (domain.Effect, domain.AcceptancePublication, error) {
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readAcceptance(ctx, tx, r.RunID)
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
		return tx.AppendEvent(ctx, domain.Event{RunID: r.RunID, Kind: "acceptance.observation_requested", EntityID: string(e.ID), Payload: string(raw), CreatedAt: d.service.now().UnixMilli()})
	})
	return e, r, err
}
func (d *AcceptanceDriver) record(ctx context.Context, e domain.Effect, r domain.AcceptancePublication, status string, result domain.RemoteCheckPublishResult, code string) error {
	return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		current, stored, err := readAcceptance(ctx, tx, r.RunID)
		if err != nil {
			return err
		}
		if stored.State != e.State || stored.Payload != e.Payload {
			return domain.ErrConflict
		}
		current.Status, current.FailureCode = status, code
		current.ObservationActive = false
		// Preserve actual observations even when they reject the approved target.
		// These diagnostics do not authorize publication or imply acceptance.
		if r.PR != nil && r.PR.Valid() {
			current.PR = r.PR
		}
		if r.Integration != nil && r.Integration.Valid() {
			current.Integration = r.Integration
		}
		if r.TestMerge != nil && r.TestMerge.Valid() {
			current.TestMerge = r.TestMerge
		}
		if result.CheckID > 0 {
			current.Result.CheckID = result.CheckID
		}
		if result.Observation != nil && result.Observation.Valid() {
			current.Result.Observation = result.Observation
		}
		return saveAcceptance(ctx, tx, stored, current, d.service.now().UnixMilli())
	})
}
func (d *AcceptanceDriver) settled(ctx context.Context, id domain.RunID) (bool, error) {
	settled := false
	err := d.service.store.Transact(ctx, func(tx ports.StateTx) error {
		r, _, err := readAcceptance(ctx, tx, id)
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
