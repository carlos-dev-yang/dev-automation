package kernel

import (
	"context"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// CollectReplay only reads completed ordinary Runs; no supplied worker verdict
// or caller-provided observation can become publication evidence.
func (s *Service) CollectReplay(ctx context.Context, actor, id string) (domain.ReplayResult, error) {
	execution, err := s.ReadReplayExecution(ctx, actor, id)
	if err != nil {
		return domain.ReplayResult{}, err
	}
	var plan domain.ReplayPlan
	var prior domain.ReplayResult
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		plan, err = tx.ReadReplayPlan(ctx, execution.Command.PlanID)
		if err != nil {
			return err
		}
		prior, err = tx.ReadReplayResult(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	})
	if err != nil {
		return domain.ReplayResult{}, err
	}
	if prior.ExecutionID != "" {
		return prior, nil
	}
	result := domain.ReplayResult{ExecutionID: id, Observations: []domain.ReplayObservation{}, CreatedAt: s.now().UnixMilli()}
	verified := map[domain.ArtifactRef]bool{}
	var firstSource *domain.SourceBinding
	sourceSet, sourceChanged := false, false
	for _, slot := range execution.Slots {
		observation, source, err := s.collectReplaySlot(ctx, execution, slot)
		if err != nil {
			return domain.ReplayResult{}, err
		}
		if sourceSet && !sameReplaySource(firstSource, source) {
			sourceChanged = true
		}
		if !sourceSet {
			firstSource = source
			sourceSet = true
		}
		for _, ref := range observation.Evidence {
			if err := s.verifyEvidence(ctx, ref); err != nil {
				return domain.ReplayResult{}, err
			}
			verified[ref] = true
		}
		result.Observations = append(result.Observations, observation)
	}
	result.Comparison = domain.CompareReplay(plan.Spec, result.Observations, verified)
	if sourceChanged {
		result.Comparison.Quality = domain.Inconclusive
		result.Comparison.Reasons = append(result.Comparison.Reasons, "source commit changed between replay slots")
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		existing, err := tx.ReadReplayResult(ctx, id)
		if err == nil {
			result = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return tx.InsertReplayResult(ctx, result)
	})
	if err != nil {
		return domain.ReplayResult{}, err
	}
	return result, nil
}
func sameReplaySource(a, b *domain.SourceBinding) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.ProjectID == b.ProjectID && a.RepoID == b.RepoID && a.Ref == b.Ref && a.OID == b.OID
}

type replayCollectedSlot struct {
	run       domain.Run
	sample    domain.EvolutionCase
	plan      domain.Plan
	candidate domain.Candidate
	attempts  []domain.Attempt
}

func (s *Service) replaySlotState(ctx context.Context, e domain.ReplayExecution, slot domain.ReplaySlot) (replayCollectedSlot, error) {
	var state replayCollectedSlot
	err := s.store.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		state.run, err = tx.ReadRun(ctx, slot.RunID)
		if err != nil {
			return err
		}
		r := state.run
		b := r.Request.Replay
		if r.Request.Actor != e.Actor || b == nil || b.ExecutionID != e.ID || b.PlanID != e.Command.PlanID || b.CaseID != slot.CaseID || b.Arm != slot.Arm || b.Iteration != slot.Iteration {
			return domain.ErrConflict
		}
		if !r.Status.Terminal() {
			return domain.ErrConflict
		}
		state.sample, err = tx.ReadEvolutionCase(ctx, slot.CaseID)
		if err != nil {
			return err
		}
		state.attempts, err = tx.Attempts(ctx, r.ID)
		if err != nil {
			return err
		}
		if r.Status != domain.RunDone {
			return nil
		}
		record, err := tx.ReadPlan(ctx, r.ID, r.PlanRevision)
		if err != nil {
			return err
		}
		state.plan = record.Plan
		steps, err := tx.ReadSteps(ctx, r.ID, r.PlanRevision)
		if err != nil {
			return err
		}
		if len(steps) != 1 {
			return domain.ErrConflict
		}
		state.candidate, err = tx.ReadCandidate(ctx, steps[0].ID)
		return err
	})
	return state, err
}
func (s *Service) collectReplaySlot(ctx context.Context, e domain.ReplayExecution, slot domain.ReplaySlot) (domain.ReplayObservation, *domain.SourceBinding, error) {
	state, err := s.replaySlotState(ctx, e, slot)
	if err != nil {
		return domain.ReplayObservation{}, nil, err
	}
	o := domain.ReplayObservation{CaseID: slot.CaseID, Arm: slot.Arm, Iteration: slot.Iteration, ExecutionID: string(slot.RunID), Calls: int64(len(state.attempts)), Results: []domain.ReplayCriterion{}, Evidence: []domain.ArtifactRef{}}
	if state.run.Status != domain.RunDone {
		return o, nil, nil
	}
	// Inquiry has a single answer-producing Attempt in the supported replay mode.
	// A continuation cannot silently stand in for a fresh comparable sample.
	if len(state.attempts) != 1 {
		return o, state.plan.Source, nil
	}
	a := state.attempts[0]
	if a.ID != state.candidate.AttemptID || a.Status != domain.AttemptExited || a.Dirty || !a.CleanupComplete || a.OutputRef != state.candidate.Report.ID || a.PlanRevision != state.run.PlanRevision {
		return o, nil, domain.ErrConflict
	}
	o.Usage = a.Usage
	facts, err := s.readReplaySample(ctx, state, a)
	if err != nil {
		return o, nil, err
	}
	m, contract, transcript, bodyRef := facts.manifest, facts.contract, facts.transcript, facts.body
	o.Evidence = facts.evidence
	if !transcript.ExitKnown || transcript.ExitCode != 0 || transcript.Truncated || transcript.TimedOut {
		return o, state.plan.Source, nil
	}
	if transcript.EffectiveModel.Known && transcript.EffectiveEffort.Known {
		observed := domain.ReplayConditions{Model: transcript.EffectiveModel.Value, Effort: transcript.EffectiveEffort.Value, SessionPolicy: m.Requested.SessionPolicy, Adapter: m.Requested.Adapter, AdapterVersion: m.AdapterVersion, Workflow: contract.Workflow, WorkflowVersion: contract.WorkflowVersion, TemplateVersion: m.AssemblerVersion, Environment: state.run.Request.Replay.Conditions.Environment}
		for _, ref := range contract.Sources {
			if ref.Kind == "skills" {
				observed.SkillVersion = ref.Snapshot.ID
			}
			if ref.Kind == "settings" {
				observed.PolicyVersion = ref.Snapshot.ID
			}
		}
		o.Conditions = &observed
	}
	if err := s.verifyEvidence(ctx, bodyRef); err != nil {
		return o, nil, err
	}
	body, err := s.evidence.Read(ctx, bodyRef)
	if err != nil {
		return o, nil, err
	}
	for _, assertion := range state.sample.Assertions {
		verdict := domain.Fail
		if assertion.Kind == "output-equals" && string(body) == assertion.Value {
			verdict = domain.Pass
		}
		o.Results = append(o.Results, domain.ReplayCriterion{ID: assertion.ID, Verdict: verdict})
	}
	return o, state.plan.Source, nil
}
func (s *Service) replayArtifact(ctx context.Context, id string) (domain.ArtifactRef, error) {
	var ref domain.ArtifactRef
	err := s.store.Transact(ctx, func(tx ports.StateTx) error { var err error; ref, err = tx.ReadArtifact(ctx, id); return err })
	if err != nil {
		return ref, err
	}
	return ref, s.verifyEvidence(ctx, ref)
}

type replaySampleEvidence struct {
	manifest   domain.ExecutionInputManifest
	contract   domain.ExecutionContract
	transcript domain.ExecutionTranscript
	body       domain.ArtifactRef
	evidence   []domain.ArtifactRef
}

func (s *Service) readReplaySample(ctx context.Context, state replayCollectedSlot, a domain.Attempt) (replaySampleEvidence, error) {
	var result replaySampleEvidence
	input, err := s.replayArtifact(ctx, a.InputRef)
	if err != nil {
		return result, err
	}
	prepared, err := contextassembly.LoadStored(ctx, s.evidence, input)
	if err != nil {
		return result, err
	}
	m := prepared.Manifest
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(prepared.Contract, &contract); err != nil {
		return result, err
	}
	if m.Binding == nil || m.Binding.RunID != state.run.ID || m.Binding.StepID != a.StepID || m.Binding.PlanRevision != a.PlanRevision || m.Binding.PlanHash != state.plan.ContractHash || m.Binding.Role != a.Role || !reflect.DeepEqual(contract.Sources, state.run.TrustSources) {
		return result, domain.ErrConflict
	}
	proof, err := s.replayArtifact(ctx, a.TranscriptRef)
	if err != nil {
		return result, err
	}
	raw, err := s.evidence.Read(ctx, proof)
	if err != nil {
		return result, err
	}
	var transcript domain.ExecutionTranscript
	if err := domain.DecodeStrictBounded(raw, &transcript, 4<<20); err != nil {
		return result, err
	}
	rawOutput, err := s.replayRawOutput(ctx, a, state.candidate.Report)
	if err != nil {
		return result, err
	}
	if transcript.SchemaVersion != "v2" || transcript.Input != input || transcript.Output != rawOutput || transcript.Usage != a.Usage || !reflect.DeepEqual(transcript.Requested, m.Requested) || transcript.OperationKey != "attempt:"+string(a.ID) {
		return result, domain.ErrConflict
	}
	if state.candidate.Target.Artifact == nil {
		return result, domain.ErrConflict
	}
	bodyRef, err := s.replayArtifact(ctx, state.candidate.Target.Artifact.ID)
	if err != nil {
		return result, err
	}
	result = replaySampleEvidence{manifest: m, contract: contract, transcript: transcript, body: bodyRef, evidence: []domain.ArtifactRef{input, proof, bodyRef, rawOutput, state.candidate.Report, state.candidate.Manifest}}
	return result, nil
}

func (s *Service) replayRawOutput(ctx context.Context, a domain.Attempt, report domain.ArtifactRef) (domain.ArtifactRef, error) {
	id := a.RawOutputRef
	if id == "" {
		id = a.OutputRef
	}
	ref, err := s.replayArtifact(ctx, id)
	if err != nil {
		return ref, err
	}
	if id == report.ID {
		return ref, nil
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		receipt, err := tx.SubmissionForAttempt(ctx, a.ID)
		if err != nil {
			return err
		}
		if receipt.AttemptID != a.ID || receipt.RunID != a.RunID || receipt.Submission.Kind != "completed" || receipt.Submission.ReportRef != report.ID {
			return domain.ErrConflict
		}
		return nil
	})
	return ref, err
}
