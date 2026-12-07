package kernel

import (
	"bytes"
	"context"
	"errors"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type feedbackSource struct {
	record domain.FeedbackRecord
	key    string
	live   bool
}

func (s *Service) ReportFeedback(ctx context.Context, actor, project, command string, body domain.FeedbackBody) (domain.FeedbackRecord, error) {
	return s.reportFeedback(ctx, command, body, func(tx ports.StateTx) (feedbackSource, error) {
		return ownerFeedbackSource(ctx, tx, actor, project, body.RunID)
	})
}
func (s *Service) ReportWorkerFeedback(ctx context.Context, token, project, command string, body domain.FeedbackBody) (domain.FeedbackRecord, error) {
	if token == "" || len(token) > 512 {
		return domain.FeedbackRecord{}, domain.ErrUnauthorized
	}
	if body.RunID != "" {
		return domain.FeedbackRecord{}, domain.ErrInvalidRequest
	}
	return s.reportFeedback(ctx, command, body, func(tx ports.StateTx) (feedbackSource, error) { return s.workerFeedbackSource(ctx, tx, token, project) })
}
func (s *Service) reportFeedback(ctx context.Context, command string, body domain.FeedbackBody, resolve func(ports.StateTx) (feedbackSource, error)) (domain.FeedbackRecord, error) {
	if strings.TrimSpace(command) == "" || len(command) > 256 {
		return domain.FeedbackRecord{}, domain.ErrInvalidRequest
	}
	if err := body.Validate(); err != nil {
		return domain.FeedbackRecord{}, err
	}
	raw, err := domain.EncodeStrict(body)
	if err != nil {
		return domain.FeedbackRecord{}, err
	}
	if len(raw) > 64<<10 {
		return domain.FeedbackRecord{}, domain.ErrInvalidRequest
	}
	id, err := newID()
	if err != nil {
		return domain.FeedbackRecord{}, err
	}
	var result domain.FeedbackRecord
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		source, err := resolve(tx)
		if err != nil {
			return err
		}
		existing, err := tx.FindFeedback(ctx, source.record.ProjectID, source.key, command)
		if err == nil {
			saved, e := domain.EncodeStrict(existing.Body)
			if e != nil {
				return e
			}
			if !bytes.Equal(saved, raw) {
				return domain.ErrConflict
			}
			result = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if !source.live {
			return domain.ErrConflict
		}
		result = source.record
		result.ID = id
		result.CommandID = command
		result.Body = body
		result.Status = "untriaged"
		result.CreatedAt = s.now().UTC().UnixMilli()
		if err := tx.InsertFeedback(ctx, source.key, result); err != nil {
			return err
		}
		if result.RunID != "" {
			return tx.AppendEvent(ctx, domain.Event{RunID: result.RunID, Kind: "feedback.received", EntityID: result.ID, Payload: result.SourceKind, CreatedAt: result.CreatedAt})
		}
		return nil
	})
	if err != nil {
		return domain.FeedbackRecord{}, err
	}
	return result, nil
}
func ownerFeedbackSource(ctx context.Context, tx ports.StateTx, actor, project string, id domain.RunID) (feedbackSource, error) {
	var source feedbackSource
	p, err := tx.ReadProject(ctx, project)
	if err != nil {
		return source, err
	}
	if actor == "" || p.Owner != actor {
		return source, domain.ErrUnauthorized
	}
	source = feedbackSource{record: domain.FeedbackRecord{Owner: actor, ProjectID: project, SourceKind: "user", RunID: id}, key: "user:" + actor, live: true}
	if id != "" {
		run, err := tx.ReadRun(ctx, id)
		if err != nil {
			return source, err
		}
		if run.Request.Actor != actor || run.Request.ProjectID != project {
			return source, domain.ErrUnauthorized
		}
		source.record.PlanRevision = run.PlanRevision
	}
	return source, nil
}
func (s *Service) workerFeedbackSource(ctx context.Context, tx ports.StateTx, token, project string) (feedbackSource, error) {
	var source feedbackSource
	a, err := tx.FindAttemptByTokenHash(ctx, tokenHash(token))
	if errors.Is(err, domain.ErrNotFound) {
		return source, domain.ErrUnauthorized
	}
	if err != nil {
		return source, err
	}
	x, err := readExecution(ctx, tx, a.ID)
	if err != nil {
		return source, err
	}
	if project != "" && project != x.run.Request.ProjectID {
		return source, domain.ErrUnauthorized
	}
	source.record = domain.FeedbackRecord{Owner: x.run.Request.Actor, ProjectID: x.run.Request.ProjectID, SourceKind: "attempt", RunID: a.RunID, AttemptID: a.ID, StepID: a.StepID, PlanRevision: a.PlanRevision, BatchID: a.BatchID, InputRef: a.InputRef}
	source.key = "attempt:" + string(a.ID)
	source.live = x.current() && x.run.Status == domain.RunActive && !x.run.CancelRequested && !a.TokenRevoked && (a.Status == domain.AttemptStarting || a.Status == domain.AttemptRunning) && a.Deadline > s.now().UTC().UnixMilli()
	if source.live {
		if err := checkLease(ctx, tx, a); err != nil {
			return source, err
		}
	}
	return source, nil
}
func (s *Service) ReadFeedback(ctx context.Context, id, actor string) (domain.FeedbackRecord, error) {
	var result domain.FeedbackRecord
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		record, err := tx.ReadFeedback(ctx, id)
		if err != nil {
			return err
		}
		p, err := tx.ReadProject(ctx, record.ProjectID)
		if err != nil {
			return err
		}
		if actor == "" || actor != p.Owner {
			return domain.ErrUnauthorized
		}
		result = record
		return nil
	})
	return result, err
}
