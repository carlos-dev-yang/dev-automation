package kernel

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// Opening a question is observable before Stop/Collect finishes. The event is a
// pointer; consumers still read current Run status/version before showing actions.
func (s *Service) insertDecision(ctx context.Context, tx ports.StateTx, decision domain.Decision) error {
	if err := tx.InsertDecision(ctx, decision); err != nil {
		return err
	}
	return tx.AppendEvent(ctx, domain.Event{RunID: decision.RunID, Kind: "decision.opened", EntityID: decision.ID, Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()})
}
