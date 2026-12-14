package kernel

import (
	"cmp"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
)

func (s *Service) attemptArtifact(ctx context.Context, id string, dst any) error {
	if s.evidence == nil || id == "" {
		return domain.ErrEvidenceUnavailable
	}
	var r domain.ArtifactRef
	err := s.store.Transact(ctx, func(tx ports.StateTx) error { var e error; r, e = tx.ReadArtifact(ctx, id); return e })
	if err != nil {
		return err
	}
	raw, err := s.evidence.Read(ctx, r)
	if err != nil {
		return err
	}
	return domain.DecodeStrict(raw, dst)
}
func (s *Service) attemptCall(ctx context.Context, r domain.Run, a domain.Attempt) domain.Call {
	c := domain.Call{ID: "attempt:" + string(a.ID), Request: string(r.ID), Run: r.ID, Attempt: a.ID, Stage: a.Purpose, Role: a.Role, Result: string(a.Status), InputStatus: "unavailable", Missing: "missing_or_unbound_transcript", Tokens: domain.Meter(domain.ExecutionUsage{})}
	for _, src := range r.TrustSources {
		if src.Kind == "settings" {
			c.Policy = src.Snapshot.Hash
		}
	}
	var m domain.ExecutionInputManifest
	if s.attemptArtifact(ctx, a.InputRef, &m) != nil || !boundAttempt(m.Binding, r, a) {
		return c
	}
	if b := r.Request.Chat; b != nil {
		c.Request = b.Root
		c.Parent = "chat:" + b.ID
		c.Tier = string(b.For(m.Requested.Mode))
		c.Policy = b.Version
	}
	c.Model = m.Requested.Model
	c.Effort = m.Requested.Effort
	c.Prompt = m.Prompt
	c.CLI = m.Requested.Adapter + "@" + m.AdapterVersion
	if s.verifyEvidence(ctx, m.Prompt) == nil {
		c.InputStatus = "prepared"
	}
	var t domain.ExecutionTranscript
	if s.attemptArtifact(ctx, a.TranscriptRef, &t) != nil || t.OperationKey != c.ID || t.Input.ID != a.InputRef || t.Usage != a.Usage {
		return c
	}
	if t.Stdin.Valid() && t.Stdin != c.Prompt {
		c.Missing = "stdin_mismatch"
		return c
	}
	if t.Stdin.Valid() && c.InputStatus == "prepared" {
		c.InputStatus = "verified"
	}
	if t.CLI != "" {
		c.CLI = t.CLI
	}
	c.Started = t.PreparedAt
	c.Ended = t.CollectedAt
	c.Elapsed = domain.Measured(t.Usage.ElapsedMillis)
	c.Tokens = domain.Meter(t.Usage)
	c.Missing = ""
	if t.EffectiveModel.Known {
		c.ObservedModel = &t.EffectiveModel.Value
	}
	if t.EffectiveEffort.Known {
		c.ObservedEffort = &t.EffectiveEffort.Value
	}
	if c.InputStatus != "verified" {
		c.Missing = "stdin_unavailable"
	}
	if !t.Usage.InputTokens.Known {
		c.Missing = "turn_total_unavailable"
	}
	if t.TimedOut || !t.ExitKnown || t.ExitCode != 0 {
		c.Result = "incomplete_execution"
	}
	return c
}
func (s *Service) RunLedger(ctx context.Context, id domain.RunID, actor string) (domain.Ledger, error) {
	r, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return domain.Ledger{}, err
	}
	if actor == "" || r.Request.Actor != actor {
		return domain.Ledger{}, domain.ErrUnauthorized
	}
	attempts, err := s.store.Attempts(ctx, id)
	if err != nil {
		return domain.Ledger{}, err
	}
	calls := make([]domain.Call, 0, len(attempts))
	if b := r.Request.Chat; b != nil {
		res, e := s.ReadChat(ctx, actor, r.Request.ProjectID, b.ID)
		if e != nil {
			return domain.Ledger{}, e
		}
		calls = append(calls, res.Ledger.Calls...)
	}
	type generation struct {
		step             domain.StepID
		revision, number int64
	}
	parents := map[generation]string{}
	for _, a := range attempts {
		if a.BatchID == "" {
			parents[generation{a.StepID, a.PlanRevision, a.Generation}] = "attempt:" + string(a.ID)
		}
	}
	for _, a := range attempts {
		c := s.attemptCall(ctx, r, a)
		if a.BatchID != "" {
			if parent, ok := parents[generation{a.StepID, a.PlanRevision, a.Generation}]; ok {
				c.Parent = parent
			}
		}
		calls = append(calls, c)
	}
	if err := s.callTimelines(ctx, id, calls); err != nil {
		return domain.Ledger{}, err
	}
	slices.SortStableFunc(calls, func(a, b domain.Call) int { return cmp.Compare(a.Started, b.Started) })
	return domain.LedgerOf(calls), nil
}

func boundAttempt(b *domain.ExecutionBinding, r domain.Run, a domain.Attempt) bool {
	return b != nil && b.RunID == r.ID && b.StepID == a.StepID && b.Role == a.Role && b.PlanRevision == a.PlanRevision && b.Generation == a.Generation && b.BatchID == a.BatchID && b.Purpose == a.Purpose && b.WorkspaceID == a.WorkspaceID
}
