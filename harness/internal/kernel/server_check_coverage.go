package kernel

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func WithServerCheckTargetReader(reader ports.PRCheckTargetReader) Option {
	return func(s *Service) { s.serverCheckTargetReader = reader }
}

func (s *Service) ObserveServerChecks(ctx context.Context, id domain.RunID, actor string, command domain.CheckCoverageCommand) (domain.CheckCoverageReceipt, error) {
	return s.observeCheckCoverage(ctx, id, actor, command, true)
}

func (s *Service) collectServerChecks(ctx context.Context, r *domain.CheckCoverageReceipt) {
	p := domain.ProtectionObservation{Scope: "server_protection_facts", Owner: r.Actor, Policy: r.Policy, Rulesets: []domain.RulesetObservation{}, Failures: []domain.ProtectionReadFailure{}, StartedAt: s.now().UnixMilli(), BasisCurrent: true,
		Command: domain.ProtectionObserveCommand{CommandID: r.Command.CommandID, ProjectID: r.Policy.Project.ID, RemoteID: r.Command.RemoteID, PolicyRevision: r.Command.PolicyRevision, PolicyHash: r.Command.PolicyHash, Reason: r.Command.Reason}}
	s.collectProtection(ctx, &p)
	p.CompletedAt = s.now().UnixMilli()
	assessment, inventory := domain.AssessProtectionBaseline(p), domain.CollectRequiredChecks(p)
	p.BaselineAssessment, p.RequiredChecks = &assessment, &inventory
	server := &domain.ServerCheckCoverage{Version: "server-status-checks-v2", Protection: p, Entries: []domain.CheckCoverageEntry{}}
	r.Server = server
	checks, failure := server.ExpectedChecks(*r)
	if failure != "" {
		server.FailureCode = failure
		return
	}
	request := domain.PRCheckTargetRequest{PR: domain.PRReadRequest{Repository: r.Link.Repository.Registration.Repository, Number: r.Link.PRNumber}, HeadOID: r.Command.CandidateOID, BaseOID: r.Command.BaseOID}
	before, err := s.serverCheckTargetReader.ReadPRCheckTarget(ctx, request)
	if err != nil || !before.Valid() || before.Request != request || !coveragePRMatches(*r, before.Before) {
		server.FailureCode = "check_target_unavailable"
		return
	}
	server.TargetBefore = &before
	r.PRBefore = &before.Before
	if r.Command.TestMergeOID != "" && before.TargetOID != r.Command.TestMergeOID {
		server.FailureCode = "approved_target_changed"
		return
	}
	for _, check := range checks {
		entry := domain.CheckCoverageEntry{Check: check}
		acceptance := r.Policy.Command.Definition.AcceptanceCheck
		if acceptance != nil && *acceptance == check && before.TargetOID != r.Command.CandidateOID && before.TargetOID != r.AcceptanceTargetOID {
			entry.FailureCode = "acceptance_target_unsupported"
		} else {
			observation, readErr := s.checkCoverageReader.ReadCurrentCheck(ctx, domain.CurrentCheckRequest{Repository: request.PR.Repository, HeadOID: before.TargetOID, Check: check})
			if observation != nil && observation.Valid() {
				entry.Observation = observation
			}
			if readErr != nil || observation != nil && !observation.Valid() {
				entry.FailureCode = "check_unavailable"
			}
		}
		entry.Status = server.EntryStatus(*r, entry)
		server.Entries = append(server.Entries, entry)
	}
	after, err := s.serverCheckTargetReader.ReadPRCheckTarget(ctx, request)
	if err == nil && after.Valid() && after.Request == request && coveragePRMatches(*r, after.Before) {
		server.TargetAfter = &after
		r.PRAfter = &after.After
	}
	r.BasisCurrent = server.TargetsCurrent(*r)
	if !r.BasisCurrent {
		server.FailureCode = "check_target_changed"
	}
}
