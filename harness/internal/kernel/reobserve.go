package kernel

import (
	"context"
	"errors"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func (s *Service) RequestMergeObservation(ctx context.Context, id domain.RunID, actor string, command domain.ReobserveCommand) (domain.ReobservationGrant, error) {
	return s.requestObservation(ctx, id, actor, "merge_pr", command)
}

func (s *Service) RequestAcceptanceObservation(ctx context.Context, id domain.RunID, actor string, command domain.ReobserveCommand) (domain.ReobservationGrant, error) {
	return s.requestObservation(ctx, id, actor, "publish_acceptance", command)
}

func (s *Service) RequestPRCreationObservation(ctx context.Context, id domain.RunID, actor string, command domain.ReobserveCommand) (domain.ReobservationGrant, error) {
	return s.requestObservation(ctx, id, actor, "create_pr", command)
}

func (s *Service) RequestSyncObservation(ctx context.Context, id domain.RunID, actor string, command domain.ReobserveCommand) (domain.ReobservationGrant, error) {
	return s.requestObservation(ctx, id, actor, "git_sync", command)
}
func (s *Service) RequestLocalObservation(ctx context.Context, id domain.RunID, actor string, command domain.ReobserveCommand) (domain.ReobservationGrant, error) {
	return s.requestObservation(ctx, id, actor, "local_integrate", command)
}

func (s *Service) requestObservation(ctx context.Context, id domain.RunID, actor, kind string, command domain.ReobserveCommand) (domain.ReobservationGrant, error) {
	var result domain.ReobservationGrant
	if !command.Valid() || !domain.ValidObservationKind(kind) {
		return result, domain.ErrInvalidRequest
	}
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if actor == "" || run.Request.Actor != actor {
			return domain.ErrUnauthorized
		}
		prior, err := tx.ReadReobservationGrant(ctx, id, kind, command.CommandID)
		if err == nil {
			if prior.Actor != actor || prior.Command != command {
				return domain.ErrConflict
			}
			result = prior
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if run.Version != command.ExpectedRunVersion {
			return domain.ErrConflict
		}
		effect, err := queueObservation(ctx, tx, id, actor, kind, command.CommandID)
		if err != nil {
			return err
		}
		result = domain.ReobservationGrant{RunID: id, EffectID: effect, Actor: actor, Kind: kind, Command: command, CreatedAt: s.now().UTC().UnixMilli()}
		raw, err := domain.EncodeStrict(result)
		if err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "management.observation_granted", EntityID: kind + ":" + command.CommandID, Payload: string(raw), CreatedAt: result.CreatedAt})
	})
	if err != nil {
		return domain.ReobservationGrant{}, err
	}
	return result, nil
}

// Only the assembled post-validation effects accept a read permit. Their
// original authority, candidate and state are retained; no new effect is made.
func queueObservation(ctx context.Context, tx ports.StateTx, id domain.RunID, actor, kind, commandID string) (domain.EffectID, error) {
	var effect domain.Effect
	var payload []byte
	var err error
	switch kind {
	case "merge_pr":
		var r domain.PRMergeRecord
		r, effect, err = readPRMerge(ctx, tx, id)
		if err == nil {
			if !canQueueObservation(r.Actor, actor, r.Status, r.ObservationPending(), r.ObservationActive) {
				return "", domain.ErrConflict
			}
			r.ObservationRequestID = commandID
			payload, err = domain.EncodeStrict(r)
		}

	case "publish_acceptance":
		var r domain.AcceptancePublication
		r, effect, err = readAcceptance(ctx, tx, id)
		if err == nil {
			if !canQueueObservation(r.Actor, actor, r.Status, r.ObservationPending(), r.ObservationActive) {
				return "", domain.ErrConflict
			}
			r.ObservationRequestID = commandID
			payload, err = domain.EncodeStrict(r)
		}

	case "create_pr":
		var r domain.PRCreation
		r, effect, err = readPRCreation(ctx, tx, id)
		if err == nil {
			if !canQueueObservation(r.Actor, actor, r.Status, r.ObservationPending(), r.ObservationActive) {
				return "", domain.ErrConflict
			}
			r.ObservationRequestID = commandID
			payload, err = domain.EncodeStrict(r)
		}
	case "git_sync":
		var r domain.SyncRecord
		r, effect, err = readSync(ctx, tx, id)
		if err == nil {
			if !canQueueObservation(r.Actor, actor, r.Status, r.ObservationPending(), r.ObservationActive) {
				return "", domain.ErrConflict
			}
			r.ObservationRequestID = commandID
			payload, err = domain.EncodeStrict(r)
		}
	case "local_integrate":
		var r domain.LocalIntegration
		r, effect, err = readLocalIntegration(ctx, tx, id)
		if err == nil {
			if !canQueueObservation(r.Actor, actor, r.Status, r.ObservationPending(), r.ObservationActive) {
				return "", domain.ErrConflict
			}
			r.ObservationRequestID = commandID
			payload, err = domain.EncodeStrict(r)
		}
	default:
		return "", domain.ErrInvalidRequest
	}
	if err != nil {
		return "", err
	}
	effect.Payload = string(payload)
	return effect.ID, tx.WriteManagedEffect(ctx, effect, "unknown")
}

func canQueueObservation(owner, actor, status string, pending, active bool) bool {
	return owner == actor && status == "unknown" && !pending && !active
}
