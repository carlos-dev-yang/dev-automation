package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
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
	if s.attemptArtifact(ctx, a.InputRef, &m) != nil || m.Binding == nil || m.Binding.RunID != r.ID || m.Binding.StepID != a.StepID || m.Binding.Role != a.Role {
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
	for _, a := range attempts {
		calls = append(calls, s.attemptCall(ctx, r, a))
	}
	return domain.LedgerOf(calls), nil
}
