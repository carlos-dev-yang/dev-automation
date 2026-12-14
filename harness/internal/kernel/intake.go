package kernel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"time"
)

type Service struct {
	checkpoints             ports.CheckpointStore
	chatCapability          domain.ExecutorCapability
	chatHost                ChatHost
	planningRetries         ports.PlanningRetryBuilder
	revisionPlanner         ports.PlanBuilder
	publicationSources      ports.PublicationSourceReader
	replayEnvironments      []domain.ReplayEnvironment
	prMerger                ports.PRMerger
	serverCheckTargetReader ports.PRCheckTargetReader
	remoteCommitReader      ports.RemoteCommitReader
	protectionReader        ports.ProtectionReader
	checkCoverageReader     ports.CurrentCheckReader
	acceptancePublisher     ports.AcceptancePublisher
	integrationInspector    ports.CandidateIntegrationInspector
	prManagement            ports.PRManagement
	prReader                ports.PRReader
	syncInspector           ports.SyncRemoteInspector
	recovery                ports.DevelopmentRecoveryPlanner
	recoveryInspector       ports.TargetInspector
	development             ports.DevelopmentPlanner
	inputs                  ports.ExecutionInputProvider
	projectInspector        ports.ProjectInspector
	operators               map[string]bool
	trustValidator          ports.TrustSnapshotValidator
	store                   ports.StateStore
	evidence                ports.EvidenceStore
	now                     func() time.Time
}

type Option func(*Service)

func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

func WithEvidence(e ports.EvidenceStore) Option { return func(s *Service) { s.evidence = e } }
func New(store ports.StateStore, options ...Option) *Service {
	s := &Service{store: store, now: time.Now}
	for _, option := range options {
		option(s)
	}
	return s
}
func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
func (s *Service) Submit(ctx context.Context, req domain.IntakeRequest) (domain.Run, error) {
	if req.Chat != nil {
		return domain.Run{}, domain.ErrUnauthorized
	}
	if err := req.Validate(); err != nil {
		return domain.Run{}, err
	}
	if req.Improvement != nil {
		if err := s.AuthorizeOperator(req.Actor); err != nil {
			return domain.Run{}, err
		}
	}
	var result domain.Run
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		result, err = s.submitRun(ctx, tx, req)
		return err
	})
	if err != nil {
		return domain.Run{}, err
	}
	return result, nil
}

// Every transport enters this common transaction boundary. Channel admission
// adds its receipt here, never a separate worker dispatch or Run state model.
func (s *Service) submitRun(ctx context.Context, tx ports.StateTx, req domain.IntakeRequest) (domain.Run, error) {
	if req.Replay != nil {
		return domain.Run{}, domain.ErrUnauthorized
	}
	return s.submitAdmittedRun(ctx, tx, req, nil)
}

func (s *Service) submitAdmittedRun(ctx context.Context, tx ports.StateTx, req domain.IntakeRequest, replaySources []domain.TrustSourceRef) (domain.Run, error) {
	project, err := tx.ReadProject(ctx, req.ProjectID)
	if err != nil {
		return domain.Run{}, err
	}
	if project.Owner != req.Actor || project.RepoID != req.RepoID {
		return domain.Run{}, domain.ErrUnauthorized
	}
	previous, err := tx.FindIntake(ctx, req.Scope(), req.ExternalKey)
	if err == nil {
		if previous.InputHash != req.Hash() {
			return domain.Run{}, domain.ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return domain.Run{}, err
	}
	id, err := newID()
	if err != nil {
		return domain.Run{}, err
	}
	run := domain.Run{ID: domain.RunID(id), Request: req, InputHash: req.Hash(), Status: domain.RunPlanning, Version: 1, PlanRevision: 1, CreatedAt: s.now().UTC().UnixMilli()}
	if req.BudgetParent != nil {
		run.ParentRunID = req.BudgetParent.RunID
	}
	if err := s.admitImprovement(ctx, tx, &run); err != nil {
		return domain.Run{}, err
	}
	if err := admitBudgetParent(ctx, tx, run); err != nil {
		return domain.Run{}, err
	}
	run.TrustSources, err = tx.ActiveSources(ctx, req.ProjectID)
	if err != nil {
		return domain.Run{}, err
	}
	if req.Replay != nil || req.Chat != nil {
		run.TrustSources = replaySources
	}
	if err := tx.InsertRun(ctx, run); err != nil {
		return domain.Run{}, err
	}
	if run.Improvement != nil {
		raw, err := domain.EncodeStrict(run.Improvement)
		if err != nil {
			return domain.Run{}, err
		}
		if err := tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "improvement.approved", EntityID: run.Improvement.Proposal.ID, Payload: string(raw), CreatedAt: run.CreatedAt}); err != nil {
			return domain.Run{}, err
		}
	}
	if err := tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "run.accepted", EntityID: string(run.ID), Payload: "{}", CreatedAt: run.CreatedAt}); err != nil {
		return domain.Run{}, err
	}
	return run, nil
}
