package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// Only the SDK handler marks the transport. Request bodies and command IDs
// cannot claim MCP provenance.
type mcpTransport struct{}

func WithMCP(ctx context.Context) context.Context {
	return context.WithValue(ctx, mcpTransport{}, true)
}
func (s *Service) recordTool(ctx context.Context, tx ports.StateTx, a domain.Attempt, kind string) error {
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
