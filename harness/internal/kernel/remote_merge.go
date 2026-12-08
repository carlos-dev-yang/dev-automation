package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithRemoteMergeConfirmation(reader ports.RemoteCommitReader, inspector ports.CandidateIntegrationInspector) Option {
	return func(s *Service) { s.remoteCommitReader = reader; s.integrationInspector = inspector }
}
func remoteMergeKey(id domain.RunID) string { return "remote_merge_confirmed:" + string(id) }

func (s *Service) observeRemoteMerge(ctx context.Context, b prReadBasis, o domain.PRObservation, accepted ValidatedResult) *domain.RemoteMergeObservation {
	if o.State != domain.PRMerged || s.remoteCommitReader == nil || s.integrationInspector == nil {
		return nil
	}
	r := &domain.RemoteMergeObservation{Version: "remote-tree-v1", RunID: b.run.ID, Actor: b.run.Request.Actor, Before: o, ObservedAt: s.now().UnixMilli()}
	if b.link != nil {
		r.Link = *b.link
	}
	if !s.prepareRemoteMergeCandidate(ctx, b, o, r, accepted) {
		return r
	}
	commit, err := s.remoteCommitReader.ReadCommit(ctx, domain.RemoteCommitRequest{Repository: o.Repository, OID: o.ResultingOID})
	if commit.Valid() {
		r.Commit = &commit
	}
	if err != nil || !commit.Valid() || commit.Repository != o.Repository || commit.OID != o.ResultingOID {
		r.FailureCode = "commit_unavailable"
		return r
	}
	if len(commit.Parents) < 1 || len(commit.Parents) > 2 || len(commit.Parents) == 2 && commit.Parents[1] != o.HeadOID {
		r.FailureCode = "unsupported_merge_relation"
		return r
	}
	integration, err := s.integrationInspector.InspectCandidateIntegration(ctx, domain.CandidateIntegrationRequest{Project: r.Project, HeadOID: o.HeadOID, BaseOID: commit.Parents[0]})
	if integration.Valid() {
		r.Integration = &integration
	}
	if err != nil || !integration.Valid() {
		r.FailureCode = "candidate_relation_unavailable"
		return r
	}
	after, err := s.prReader.ReadPR(ctx, domain.PRReadRequest{Repository: o.Repository, Number: o.Number})
	if after.Valid() {
		r.After = &after
	}
	if err != nil {
		r.FailureCode = "pr_recheck_unavailable"
		return r
	}
	if !r.Confirmed() {
		r.FailureCode = "merge_relation_mismatch"
	}
	return r
}
func prospectivePRLink(b prReadBasis, accepted ValidatedResult, o domain.PRObservation, now int64) domain.PRLink {
	return domain.PRLink{RunID: b.run.ID, Actor: b.run.Request.Actor, Repository: b.repository, PRID: o.ID, PRNumber: o.Number, PlanRevision: b.run.PlanRevision, Candidate: accepted.Candidate, BatchID: accepted.Verification.ID, ContractHash: accepted.Verification.ContractHash, CreatedAt: now}
}
func samePRLinkScope(a, b domain.PRLink) bool {
	a.CreatedAt = 0
	b.CreatedAt = 0
	return reflect.DeepEqual(a, b)
}
func readConfirmedRemoteMerge(ctx context.Context, tx ports.StateTx, id domain.RunID) (domain.RemoteMergeObservation, error) {
	var r domain.RemoteMergeObservation
	e, err := tx.ReadEffectByKey(ctx, remoteMergeKey(id))
	if err != nil {
		return r, err
	}
	if err := domain.DecodeStrict([]byte(e.Payload), &r); err != nil {
		return r, err
	}
	if e.ID != domain.EffectID(remoteMergeKey(id)) || e.Kind != "remote_merge_confirmed" || e.RunID != id || e.State != "succeeded" || r.RunID != id || !r.Confirmed() {
		return r, domain.ErrConflict
	}
	return r, nil
}
func (s *Service) recordRemoteMerge(ctx context.Context, tx ports.StateTx, receipt *domain.PRObservationReceipt, link domain.PRLink) error {
	r := receipt.Merge
	if r == nil || !r.Confirmed() {
		return nil
	}
	if !samePRLinkScope(r.Link, link) {
		r.FailureCode = "link_changed"
		return nil
	}
	r.Link = link
	project, err := tx.ReadProject(ctx, r.Project.ID)
	if err != nil {
		return err
	}
	candidate, err := tx.ReadCandidate(ctx, r.Link.Candidate.StepID)
	if err != nil {
		return err
	}
	if project != r.Project || !reflect.DeepEqual(candidate, r.Link.Candidate) {
		r.FailureCode = "local_basis_changed"
		return nil
	}
	prior, err := readConfirmedRemoteMerge(ctx, tx, r.RunID)
	if err == nil {
		if !reflect.DeepEqual(prior.Link, r.Link) || prior.Project != r.Project || prior.Commit.OID != r.Commit.OID {
			r.FailureCode = "confirmation_conflict"
		}
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	raw, err := domain.EncodeStrict(r)
	if err != nil {
		return err
	}
	key := remoteMergeKey(r.RunID)
	if err := tx.InsertEffect(ctx, domain.Effect{ID: domain.EffectID(key), RunID: r.RunID, Kind: "remote_merge_confirmed", Key: key, State: "succeeded", Payload: string(raw), CreatedAt: r.ObservedAt}); err != nil {
		return err
	}
	run, err := tx.ReadRun(ctx, r.RunID)
	if err != nil {
		return err
	}
	if run.Status == domain.RunWaiting && run.WaitReason == "remote_integration" && run.Request.Goal == domain.GoalMerged && !run.CancelRequested {
		_, err := activateRemoteCompletion(ctx, tx, run, r.ObservedAt)
		return err
	}
	if run.Status == domain.RunDone {
		return scheduleIntegrationFinalization(ctx, tx, r.RunID, r.ObservedAt)
	}
	return nil
}

func (s *Service) prepareRemoteMergeCandidate(ctx context.Context, b prReadBasis, o domain.PRObservation, r *domain.RemoteMergeObservation, accepted ValidatedResult) bool {
	if !remoteActionState(b.run) || b.run.CancelRequested {
		r.FailureCode = "run_not_complete"
		return false
	}
	var err error
	if accepted.RunID == "" {
		accepted, err = s.ReadValidatedResult(ctx, b.run.ID, r.Actor)
	}
	if err != nil {
		r.FailureCode = "validation_unavailable"
		return false
	}
	if b.link == nil {
		r.Link = prospectivePRLink(b, accepted, o, r.ObservedAt)
	}
	if !reflect.DeepEqual(r.Link.Candidate, accepted.Candidate) || r.Link.BatchID != accepted.Verification.ID || r.Link.ContractHash != accepted.Verification.ContractHash || !prHeadMatches(r.Link, o) || !prBaseMatches(r.Link, o) || o.ID != r.Link.PRID {
		r.FailureCode = "candidate_mismatch"
		return false
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		r.Project, err = tx.ReadProject(ctx, b.run.Request.ProjectID)
		return err
	})
	if err != nil {
		r.FailureCode = "project_unavailable"
		return false
	}
	return true
}
