package kernel

import (
	"context"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// Revoke unissued actions in the same transaction as Run cancellation. Issued
// actions retain their facts and can only be observed, never dispatched again.
func cancelPendingRemote(ctx context.Context, tx ports.StateTx, id domain.RunID, now int64) error {
	for _, kind := range []string{"create_pr", "publish_acceptance", "merge_pr"} {
		var err error
		switch kind {
		case "create_pr":
			r, e, readErr := readPRCreation(ctx, tx, id)
			err = readErr
			if err == nil && r.Status == "pending" {
				r.Status = "cancelled"
				err = savePRCreation(ctx, tx, e, r, now)
			}
		case "publish_acceptance":
			r, e, readErr := readAcceptance(ctx, tx, id)
			err = readErr
			if err == nil && r.Status == "pending" {
				r.Status = "cancelled"
				err = saveAcceptance(ctx, tx, e, r, now)
			}
		case "merge_pr":
			r, e, readErr := readPRMerge(ctx, tx, id)
			err = readErr
			if err == nil && r.Status == "pending" {
				r.Status = "cancelled"
				err = savePRMerge(ctx, tx, e, r, now)
			}
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	return nil
}
