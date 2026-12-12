package kernel

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
)

func (s *Service) RegisterEvidence(ctx context.Context, ref domain.ArtifactRef) error {
	if err := s.verifyEvidence(ctx, ref); err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx ports.StateTx) error { return tx.PutArtifact(ctx, ref) })
}

type terminalSnapshot struct {
	ready       *prReadyReceipt
	remoteMerge *domain.RemoteMergeObservation
	sync        *domain.SyncRecord
	inputs      []domain.ArtifactRef
	run         domain.Run
	status      domain.RunStatus
	steps       []domain.Step
	attempts    []domain.Attempt
	refs        []domain.ArtifactRef
	candidates  []domain.Candidate
	batches     []domain.EvaluationBatch
	policy      string
}

func terminalState(ctx context.Context, tx ports.StateTx, id domain.RunID) (terminalSnapshot, error) {
	var x terminalSnapshot
	r, err := tx.ReadRun(ctx, id)
	if err != nil {
		return x, err
	}
	x.run = r
	x.policy, err = tx.ReadCleanupPolicy(ctx, id)
	if err != nil {
		return x, err
	}
	x.steps, err = tx.ReadSteps(ctx, id, r.PlanRevision)
	if err != nil {
		return x, err
	}
	x.attempts, err = tx.Attempts(ctx, id)
	if err != nil {
		return x, err
	}
	if err := x.collectAttemptEvidence(ctx, tx); err != nil {
		return x, err
	}
	unsafe, err := tx.HasUnsafeEffects(ctx, id)
	if err != nil {
		return x, err
	}
	if unsafe {
		return x, domain.ErrConflict
	}
	if r.Status == domain.RunStopping && r.CancelRequested {
		x.status = domain.RunCancelled
		return x, nil
	}
	if r.Status != domain.RunActive || r.CancelRequested || len(x.steps) == 0 {
		return x, domain.ErrConflict
	}
	if err := x.collectAcceptedSteps(ctx, tx); err != nil {
		return x, err
	}
	err = x.resolveGoal(ctx, tx)
	return x, err
}

func (x *terminalSnapshot) resolveGoal(ctx context.Context, tx ports.StateTx) error {
	switch x.run.Request.Goal {
	case domain.GoalValidated:
		// A planning proposal and Gate 0 establish readiness, not delivery of
		// the requested implementation. Query artifacts use GoalAnswer.
		if x.candidates[len(x.candidates)-1].Target.Kind != domain.TargetCommit || x.steps[len(x.steps)-1].Spec.Kind == domain.StepPlan {
			return domain.ErrConflict
		}
		x.status = domain.RunDone
	case domain.GoalPRReady, domain.GoalMerged:
		return x.resolveRemoteGoal(ctx, tx)
	case domain.GoalSynced:
		proof, err := syncedGoalProof(ctx, tx, x.run)
		if err != nil {
			return err
		}
		x.sync = &proof
		x.status = domain.RunDone
	case domain.GoalAnswer:
		if x.candidates[len(x.candidates)-1].Target.Kind != domain.TargetArtifact {
			return domain.ErrConflict
		}
		x.status = domain.RunDone
	default:
		return domain.ErrUnsupported // PR/merge require their integration ledger, never a supplied boolean.
	}
	return nil
}
func (s *Service) FinishRun(ctx context.Context, id domain.RunID) (domain.Run, error) {
	r, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return r, err
	}
	if r.Status.Terminal() {
		_, err := s.store.ReadFinalization(ctx, id)
		return r, err
	}
	var snapshot terminalSnapshot
	err = s.store.Transact(ctx, func(tx ports.StateTx) error { var err error; snapshot, err = terminalState(ctx, tx, id); return err })
	if err != nil {
		return domain.Run{}, err
	}
	if err := s.verifyTerminalEvidence(ctx, snapshot); err != nil {
		return domain.Run{}, err
	}
	raw, err := domain.EncodeStrict(struct {
		Run       domain.Run                     `json:"run"`
		Outcome   domain.RunStatus               `json:"outcome"`
		Artifacts []domain.ArtifactRef           `json:"artifacts"`
		Inputs    []domain.ArtifactRef           `json:"inputs"`
		Sync      *domain.SyncRecord             `json:"sync,omitempty"`
		PRReady   *prReadyReceipt                `json:"pr_ready,omitempty"`
		Merge     *domain.RemoteMergeObservation `json:"merge,omitempty"`
	}{snapshot.run, snapshot.status, snapshot.refs, snapshot.inputs, snapshot.sync, snapshot.ready, snapshot.remoteMerge})
	if err != nil {
		return domain.Run{}, err
	}
	staged, err := s.evidence.Stage(ctx, bytes.NewReader(raw), domain.MaxArtifactBytes)
	if err != nil {
		return domain.Run{}, err
	}
	manifest, err := s.evidence.Finalize(ctx, staged)
	if err != nil {
		return domain.Run{}, err
	}
	var result domain.Run
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := terminalState(ctx, tx, id)
		if err != nil {
			return err
		}
		if !sameTerminalSnapshot(current, snapshot) {
			return domain.ErrConflict
		}
		facts := domain.TransitionFacts{CancelRequested: current.run.CancelRequested, GoalSatisfied: current.status == domain.RunDone, EvidenceReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}
		if err := domain.CheckRunTransition(current.run.Status, current.status, facts); err != nil {
			return err
		}
		if err := tx.PutArtifact(ctx, manifest); err != nil {
			return err
		}
		current.run.Status = current.status
		current.run.WaitReason = ""
		if current.status == domain.RunCancelled {
			for _, step := range current.steps {
				if step.Status == domain.StepAccepted || step.Status == domain.StepCancelled {
					continue
				}
				if err := domain.CheckStepTransition(step.Spec.Kind, step.Status, domain.StepCancelled, facts); err != nil {
					return err
				}
				step.Status = domain.StepCancelled
				if err := tx.CASStep(ctx, step, step.Version); err != nil {
					return err
				}
			}
		}
		if err := tx.CASRun(ctx, current.run, current.run.Version); err != nil {
			return err
		}
		eid := domain.EffectID("post_run_finalize:" + string(id))
		if err := tx.InsertEffect(ctx, domain.Effect{ID: eid, RunID: id, Kind: "post_run_finalize", Key: string(eid), State: "pending", Payload: "{}", CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		if err := tx.InsertFinalization(ctx, domain.Finalization{RunID: id, EffectID: eid, PolicyVersion: current.policy, Status: "pending", Manifest: manifest}); err != nil {
			return err
		}
		if err := tx.CancelPendingWorkEffects(ctx, id); err != nil {
			return err
		}
		if err := tx.ReleaseStableReservations(ctx, id); err != nil {
			return err
		}
		if err := tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "run.terminal", EntityID: string(id), Payload: string(current.status), CreatedAt: s.now().UTC().UnixMilli()}); err != nil {
			return err
		}
		result = current.run
		result.Version++
		return nil
	})
	if err != nil {
		return domain.Run{}, err
	}
	return result, nil
}

func sameTerminalSnapshot(a, b terminalSnapshot) bool {
	if !reflect.DeepEqual(a.ready, b.ready) || !reflect.DeepEqual(a.remoteMerge, b.remoteMerge) || !reflect.DeepEqual(a.sync, b.sync) || a.run.Version != b.run.Version || a.status != b.status || len(a.steps) != len(b.steps) || len(a.attempts) != len(b.attempts) {
		return false
	}
	for i, step := range a.steps {
		if step.ID != b.steps[i].ID || step.Version != b.steps[i].Version {
			return false
		}
	}
	for i, attempt := range a.attempts {
		if attempt.ID != b.attempts[i].ID || attempt.OutputRef != b.attempts[i].OutputRef || attempt.InputRef != b.attempts[i].InputRef || attempt.TranscriptRef != b.attempts[i].TranscriptRef || attempt.RawOutputRef != b.attempts[i].RawOutputRef {
			return false
		}
	}
	return true
}

func (s *Service) verifyTerminalEvidence(ctx context.Context, snapshot terminalSnapshot) error {
	if len(snapshot.inputs) > 0 && s.inputs == nil {
		return domain.ErrUnsupported
	}
	for _, input := range snapshot.inputs {
		if err := s.inputs.Verify(ctx, input); err != nil {
			return err
		}
	}
	if err := s.verifyEvidence(ctx, snapshot.refs...); err != nil {
		return err
	}
	for _, batch := range snapshot.batches {
		if len(batch.Roles) > 0 {
			checked, err := s.evaluateBatch(ctx, batch)
			if err != nil {
				return err
			}
			if checked.Result != domain.Pass {
				return domain.ErrEvidenceUnavailable
			}
		}
	}
	for _, candidate := range snapshot.candidates {
		if err := s.verifyCandidateEvidence(ctx, candidate); err != nil {
			return err
		}
	}
	return nil
}

func (x *terminalSnapshot) collectAttemptEvidence(ctx context.Context, tx ports.StateTx) error {
	for _, a := range x.attempts {
		if a.Status != domain.AttemptExited || !a.CleanupComplete || (a.Handle.Adapter == "local" && a.StartOutcome != "not_started" && a.RawOutputRef == "") {
			return domain.ErrConflict
		}
		ref, err := tx.ReadArtifact(ctx, a.OutputRef)
		if err != nil {
			return err
		}
		x.refs = append(x.refs, ref)
		if a.RawOutputRef != "" && a.RawOutputRef != a.OutputRef {
			raw, err := tx.ReadArtifact(ctx, a.RawOutputRef)
			if err != nil {
				return err
			}
			x.refs = append(x.refs, raw)
		}
		if a.TranscriptRef != "" {
			transcript, err := tx.ReadArtifact(ctx, a.TranscriptRef)
			if err != nil {
				return err
			}
			x.refs = append(x.refs, transcript)
		}
		input, err := tx.ReadArtifact(ctx, a.InputRef)
		if err != nil {
			return err
		}
		x.inputs = append(x.inputs, input)
	}
	return nil
}

func (x *terminalSnapshot) collectAcceptedSteps(ctx context.Context, tx ports.StateTx) error {
	record, err := tx.ReadPlan(ctx, x.run.ID, x.run.PlanRevision)
	if err != nil {
		return err
	}
	if len(record.Plan.Steps) != len(x.steps) {
		return domain.ErrConflict
	}
	for i, step := range x.steps {
		if step.Status != domain.StepAccepted || step.Ordinal != i || !reflect.DeepEqual(step.Spec, record.Plan.Steps[i]) {
			return domain.ErrConflict
		}
		if step.Spec.ManagedProof {
			if err := terminalInquiryProof(ctx, tx, step); err != nil {
				return err
			}
		}
		b, err := tx.ReadBatch(ctx, step.CurrentBatchID)
		if err != nil {
			return err
		}
		c, err := tx.ReadCandidate(ctx, step.ID)
		if err != nil {
			return err
		}
		if !acceptedBinding(x.run, record.Plan, step, c, b) {
			return domain.ErrEvidenceUnavailable
		}
		if err := batchQuiescent(ctx, tx, b); err != nil {
			return err
		}
		if err := evaluatorCandidateSource(ctx, tx, step, c); err != nil {
			return err
		}
		x.batches = append(x.batches, b)
		x.candidates = append(x.candidates, c)
		for _, check := range b.CheckResults {
			x.refs = append(x.refs, check.Output)
		}
	}
	return nil
}
