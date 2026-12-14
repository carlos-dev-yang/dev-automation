package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"slices"
)

// Only the SDK handler marks the transport. Request bodies and command IDs
// cannot claim MCP provenance.
type mcpTransport struct{}

func WithMCP(ctx context.Context) context.Context {
	return context.WithValue(ctx, mcpTransport{}, true)
}
func (s *Service) recordTool(ctx context.Context, tx ports.StateTx, a domain.Attempt, kind string) error {
	if kind == "mcp.submit" {
		step, err := tx.ReadStep(ctx, a.StepID)
		if err != nil {
			return err
		}
		if slices.Contains(step.Spec.ManagedRoles, a.Role) {
			p, err := readManagedProof(ctx, tx, a)
			if err != nil {
				return err
			}
			if ctx.Value(mcpTransport{}) != true || !p.guide {
				return domain.ErrUnauthorized
			}
		}
	}
	if ctx.Value(mcpTransport{}) != true {
		return nil
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: a.RunID, Kind: kind, EntityID: string(a.ID), Payload: "{}", CreatedAt: s.now().UnixMilli()})
}

type managedProof struct {
	guide, submit bool
	submittedAt   int64
}

func (p *managedProof) observe(id domain.AttemptID, e domain.EventNotice) {
	if e.EntityID != string(id) {
		return
	}
	switch e.Kind {
	case "mcp.guide":
		p.guide = true
	case "mcp.submit":
		p.submit = true
		p.submittedAt = e.CreatedAt
	}
}
func (p managedProof) complete() bool { return p.guide && p.submit }
func readManagedProof(ctx context.Context, tx ports.StateTx, a domain.Attempt) (managedProof, error) {
	var p managedProof
	var cursor int64
	for {
		page, err := tx.RunEventPage(ctx, a.RunID, cursor)
		if err != nil {
			return p, err
		}
		for _, e := range page.Events {
			p.observe(a.ID, e)
		}
		if !page.HasMore || p.complete() {
			return p, nil
		}
		cursor = page.NextSequence
	}
}

// Preserve the observation and wait atomically. Triage still requires review.
func (s *Service) missingProof(ctx context.Context, tx ports.StateTx, x executionState) error {
	a := x.attempt
	id, err := newID()
	if err != nil {
		return err
	}
	f := domain.FeedbackRecord{ID: id, CommandID: "managed-proof", ProjectID: x.run.Request.ProjectID, Owner: x.run.Request.Actor, SourceKind: "kernel", RunID: a.RunID, AttemptID: a.ID, StepID: a.StepID, PlanRevision: a.PlanRevision, InputRef: a.InputRef, Status: "untriaged", CreatedAt: s.now().UnixMilli(),
		Body: domain.FeedbackBody{RunID: a.RunID, Category: "harness", Summary: "Managed attempt lacks same-attempt guide and submit proof", Details: "Compare authenticated tool events with the provider transcript. Review access, completion policy and the file-only exception separately.", ClaimedEvidenceRefs: []string{a.InputRef, a.OutputRef}}}
	if a.TranscriptRef != "" {
		f.Body.ClaimedEvidenceRefs = append(f.Body.ClaimedEvidenceRefs, a.TranscriptRef)
	}
	if err := tx.InsertFeedback(ctx, "kernel:"+string(a.ID), f); err != nil {
		return err
	}
	if err := tx.AppendEvent(ctx, domain.Event{RunID: a.RunID, Kind: "feedback.received", EntityID: id, Payload: f.SourceKind, CreatedAt: f.CreatedAt}); err != nil {
		return err
	}
	return s.waitExecution(ctx, tx, x, "evidence_unavailable")
}

func managedReceipt(ctx context.Context, tx ports.StateTx, a domain.Attempt) (bool, error) {
	p, err := readManagedProof(ctx, tx, a)
	if err != nil || !p.complete() {
		return false, err
	}
	r, err := tx.SubmissionForAttempt(ctx, a.ID)
	return r.AttemptID == a.ID && r.RunID == a.RunID && r.Submission.ReportRef == a.OutputRef, err
}

func (s *Service) recordDelivery(ctx context.Context, tx ports.StateTx, a domain.Attempt, d domain.Delivery) error {
	if ctx.Value(mcpTransport{}) != true {
		if d.Managed {
			return domain.ErrUnauthorized
		}
		return nil
	}
	if d.Input != a.InputRef || len(d.Request) > 256 {
		return domain.ErrConflict
	}
	if d.Managed {
		prior, err := tx.DeliveryHistory(ctx, a.ID)
		if err != nil {
			return err
		}
		if err := chargeDelivery(&d, prior); err != nil {
			return err
		}
	}
	raw, err := domain.EncodeStrict(d)
	if err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: a.RunID, EntityID: string(a.ID), Kind: "mcp." + d.Kind, CreatedAt: s.now().UnixMilli(), Payload: string(raw)})
}
func chargeDelivery(d *domain.Delivery, prior []domain.Delivery) error {
	if d.Request == "" || d.Bytes <= 0 {
		return domain.ErrInvalidRequest
	}
	if d.Kind == "read" && len(prior) == 0 {
		return domain.ErrUnauthorized
	}
	for _, p := range prior {
		if p.Bundle != d.Bundle || p.Input != d.Input {
			return domain.ErrConflict
		}
		if p.Kind == d.Kind && p.Path == d.Path && p.Offset == d.Offset && p.Limit == d.Limit && slices.Equal(p.Skills, d.Skills) {
			d.Reread = true
		}
		if p.Request == d.Request {
			if p.Hash != d.Hash || p.Offset != d.Offset || p.Limit != d.Limit || p.ReasonHash != d.ReasonHash {
				return domain.ErrConflict
			}
			d.Replay = true
		}
		if !p.Replay {
			d.Remaining -= p.Bytes
		}
	}
	if !d.Replay {
		d.Remaining -= d.Bytes
	}
	if d.Remaining < 0 {
		return domain.ErrInputBudget
	}
	return nil
}
