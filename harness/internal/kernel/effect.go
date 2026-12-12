package kernel

import (
	"context"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"slices"
	"strings"
	"time"
)

// A proposal can explain an approved change. It never activates a decision.
func (s *Service) verifyProposalLink(ctx context.Context, p domain.DecisionPin) error {
	if p.ProposalID == "" && p.ReviewID == "" {
		return nil
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		_, _, err := decisionReview(ctx, tx, p)
		return err
	})
}
func decisionReview(ctx context.Context, tx ports.StateTx, p domain.DecisionPin) (domain.ImprovementProposal, domain.FindingReview, error) {
	proposal, e := tx.ReadImprovementProposal(ctx, p.ProposalID)
	var review domain.FindingReview
	if e != nil {
		return proposal, review, e
	}
	if proposal.ProjectID != p.Project || proposal.Command.Kind != "control" || !slices.Contains(proposal.Command.Paths, p.Path) || len(proposal.Command.Findings) != 1 {
		return proposal, review, domain.ErrConflict
	}
	v := proposal.Command.Findings[0]
	review, e = tx.ReadFindingReview(ctx, v.ID, p.ReviewID)
	if e != nil {
		return proposal, review, e
	}
	f := review.Result
	if f.Version != v.Version || f.ProjectID != p.Project || f.Owner != proposal.Actor || f.Status != "confirmed" || f.Source.RunID == "" {
		return proposal, review, domain.ErrConflict
	}
	return proposal, review, nil
}
func checkObservation(b domain.EvaluationBatch, id string, required bool) (domain.CheckSpec, domain.Verdict) {
	if b.Status != "finished" || b.SourceChanged {
		return domain.CheckSpec{}, ""
	}
	for _, spec := range b.Checks {
		if spec.ID != id || spec.Required != required {
			continue
		}
		for _, r := range b.CheckResults {
			if r.ID == id && !r.Advisory && !r.SourceChanged && r.Target.Equal(b.Target) && r.DefinitionHash == spec.DefinitionHash && r.Output.Valid() {
				spec.Required = false
				return spec, r.Verdict
			}
		}
	}
	return domain.CheckSpec{}, ""
}
func checkEffect(before, after domain.EvaluationBatch, id string) string {
	a, old := checkObservation(before, id, false)
	b, now := checkObservation(after, id, true)
	if !publicLabel.MatchString(id) || !reflect.DeepEqual(a, b) || old != domain.Fail || now != domain.Fail || before.Result.Result != domain.Pass || after.Result.Result != domain.Fail {
		return ""
	}
	if !isolatedChange(before, after, id) {
		return ""
	}
	return fmt.Sprintf("검사 %s 실패 · 선택 검사로 PASS → 필수 검사로 FAIL", id)
}

// Reapply the old policy to the new observations. Another blocker
// or a missing required result precludes attribution to this decision.
func isolatedChange(before, after domain.EvaluationBatch, id string) bool {
	if !boundChecks(before) || !boundChecks(after) || !slices.Equal(before.Roles, after.Roles) {
		return false
	}
	prior, ok := before.CheckOutcome()
	if !ok || prior.Result != domain.Pass {
		return false
	}
	after.Checks = slices.Clone(after.Checks)
	for i, c := range after.Checks {
		if c.ID == id {
			after.Checks[i].Required = false
		}
	}
	outcome, complete := after.CheckOutcome()
	return complete && outcome.Result == domain.Pass && reflect.DeepEqual(before.Checks, after.Checks)
}
func (s *Service) availableOutputs(ctx context.Context, batches ...domain.EvaluationBatch) bool {
	for _, b := range batches {
		for _, result := range b.CheckResults {
			if s.verifyEvidence(ctx, result.Output) != nil {
				return false
			}
		}
	}
	return true
}
func stamp(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.DateTime) + " UTC" }
func (s *Service) describeEffects(ctx context.Context, run domain.Run, out *strings.Builder, applied map[string]domain.DecisionHeader) error {
	if len(applied) == 0 || s.evidence == nil {
		return nil
	}
	for _, src := range run.TrustSources {
		if src.Kind != "settings" {
			continue
		}
		raw, e := s.evidence.Read(ctx, src.Snapshot)
		if e != nil {
			return e
		}
		var cfg domain.SettingsSnapshot
		if e := domain.DecodeStrict(raw, &cfg); e != nil {
			return e
		}
		events, e := s.store.ActivationEvents(ctx, src.Kind, src.Scope)
		if e != nil {
			return e
		}
		for _, a := range events {
			if a.Generation != src.Generation || a.Snapshot != src.Snapshot {
				continue
			}
			fmt.Fprintf(out, "\n- 설정 승인 %s · 승인 참조 해시 %s\n", stamp(a.CreatedAt), domain.Digest([]byte(a.ApprovalRef)))
			for _, pin := range cfg.DecisionPins {
				h, ok := applied[pin.SectionHash]
				if !ok || pin.Project != run.Request.ProjectID || pin.ID != h.ID {
					continue
				}
				fmt.Fprintf(out, "- 결정 원문 해시 %s · Git %s\n", pin.SectionHash, pin.OID)
				if pin.ProposalID != "" {
					if err := s.describeComparison(ctx, run, pin, h, out); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
func (s *Service) describeComparison(ctx context.Context, run domain.Run, p domain.DecisionPin, h domain.DecisionHeader, out *strings.Builder) error {
	var before, after domain.EvaluationBatch
	comparable := false
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		proposal, review, e := decisionReview(ctx, tx, p)
		if e != nil {
			return e
		}
		f := review.Result
		if f.Owner != run.Request.Actor {
			return domain.ErrUnauthorized
		}
		fmt.Fprintf(out, "- 최초 실행 %s · 제보 %s · %s\n- 확인 원인 %s · %s\n- 개선 제안 %s · 검증 정책 · %s\n", f.Source.RunID, f.Source.ID, stamp(f.Source.CreatedAt), f.ConfirmedCause, stamp(review.CreatedAt), proposal.ID, stamp(proposal.CreatedAt))
		old, e := tx.ReadRun(ctx, f.Source.RunID)
		if e != nil {
			return e
		}
		if old.Request.Actor != run.Request.Actor || old.Request.ProjectID != run.Request.ProjectID {
			return domain.ErrUnauthorized
		}
		before, e = lastReview(ctx, tx, old.ID, f.Source.PlanRevision)
		if e != nil {
			return e
		}
		after, e = lastReview(ctx, tx, run.ID, run.PlanRevision)
		if e != nil {
			return e
		}
		comparable = old.Request.Text == run.Request.Text && old.CreatedAt < run.CreatedAt
		return nil
	})
	if err != nil {
		return err
	}
	if comparable {
		for _, id := range h.RequireChecks {
			if effect := checkEffect(before, after, id); effect != "" && s.availableOutputs(ctx, before, after) {
				fmt.Fprintf(out, "- 관측된 판정 차이 · %s · %s → %s\n", effect, before.ID, after.ID)
				return nil
			}
		}
	}
	out.WriteString("- 결정 적용 후 재발 방지 효과 미확인\n")
	return nil
}
func lastReview(ctx context.Context, tx ports.StateTx, id domain.RunID, revision int64) (domain.EvaluationBatch, error) {
	steps, e := tx.ReadSteps(ctx, id, revision)
	if e != nil || len(steps) == 0 || steps[len(steps)-1].CurrentBatchID == "" {
		return domain.EvaluationBatch{}, e
	}
	return tx.ReadBatch(ctx, steps[len(steps)-1].CurrentBatchID)
}
func (s *Service) describeHistory(ctx context.Context, id domain.RunID, out *strings.Builder) error {
	events, err := s.store.Events(ctx, id, 0)
	if err != nil {
		return err
	}
	for _, e := range events {
		switch e.Kind {
		case "repair.implementation", "repair.environment", "design.restored", "feedback.received", "decision.answered":
			fmt.Fprintf(out, "- %s · %s\n", stamp(e.CreatedAt), e.Kind)
		case "verification.finished":
			if domain.Verdict(e.Payload).Valid() {
				fmt.Fprintf(out, "- %s · 재검토 기록 %s\n", stamp(e.CreatedAt), e.Payload)
			}
		}
	}
	return nil
}
