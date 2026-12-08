package kernel

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func remoteGoal(g domain.CompletionGoal) bool {
	return g == domain.GoalPRReady || g == domain.GoalMerged
}
func remoteActionState(run domain.Run) bool {
	return run.Status == domain.RunDone || remoteGoal(run.Request.Goal) && run.Status == domain.RunWaiting && run.WaitReason == "remote_integration"
}

// AwaitRemoteGoal keeps the verified work and original goal while independent
// explicit approvals drive Sync/PR/acceptance/merge. It allocates no model call.
func (s *Service) AwaitRemoteGoal(ctx context.Context, id domain.RunID) (domain.Run, error) {
	run, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return run, err
	}
	if _, err := s.ReadValidatedResult(ctx, id, run.Request.Actor); err != nil {
		return domain.Run{}, err
	}
	var result domain.Run
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if !remoteGoal(current.Request.Goal) || current.CancelRequested || current.Version != run.Version {
			return domain.ErrConflict
		}
		if current.Status == domain.RunWaiting && current.WaitReason == "remote_integration" {
			result = current
			return nil
		}
		if current.Status != domain.RunActive {
			return domain.ErrConflict
		}
		if err := domain.CheckRunTransition(current.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: "remote_integration"}); err != nil {
			return err
		}
		current.Status, current.WaitReason = domain.RunWaiting, "remote_integration"
		if err := tx.CASRun(ctx, current, current.Version); err != nil {
			return err
		}
		result = current
		result.Version++
		return tx.AppendEvent(ctx, domain.Event{RunID: id, Kind: "run.remote_integration", EntityID: string(id), CreatedAt: s.now().UnixMilli()})
	})
	return result, err
}
func readyKey(id domain.RunID) string { return "pr_ready:" + string(id) }

type prReadyReceipt struct {
	Command  domain.AcceptancePublishCommand `json:"command"`
	Coverage domain.CheckCoverageReceipt     `json:"coverage"`
}

func readReady(ctx context.Context, tx ports.StateTx, id domain.RunID) (prReadyReceipt, error) {
	var result prReadyReceipt
	r := &result.Coverage
	e, err := tx.ReadEffectByKey(ctx, readyKey(id))
	if err != nil {
		return result, err
	}
	if err := domain.DecodeStrict([]byte(e.Payload), &result); err != nil {
		return result, err
	}
	expected := domain.CheckCoverageCommand(result.Command)
	expected.CommandID = r.Command.CommandID
	if result.Command.Validate() != nil || expected != r.Command || e.RunID != id || e.Kind != "pr_ready" || e.State != "succeeded" || r.RunID != id || !r.Valid() || !r.RequirementsSatisfied || r.Server == nil || r.Server.Protection.BaselineAssessment == nil || r.Server.Protection.BaselineAssessment.Status != "confirmed" || r.PRAfter == nil || r.PRAfter.Draft {
		return result, domain.ErrConflict
	}
	return result, nil
}

// AcceptPRReady is owner acceptance of the current non-draft PR/checks. It is
// not permission to merge; server reviews and other rules still apply at merge.
func (s *Service) AcceptPRReady(ctx context.Context, id domain.RunID, actor string, c domain.AcceptancePublishCommand) (domain.Run, error) {
	var result domain.Run
	if err := c.Validate(); err != nil {
		return result, err
	}
	run, err := s.store.ReadRun(ctx, id)
	if err != nil {
		return result, err
	}
	if actor == "" || run.Request.Actor != actor || !s.operators[actor] {
		return result, domain.ErrUnauthorized
	}
	var prior prReadyReceipt
	err = s.store.Transact(ctx, func(tx ports.StateTx) error { var err error; prior, err = readReady(ctx, tx, id); return err })
	if err == nil {
		if prior.Command != c {
			return result, domain.ErrConflict
		}
		return run, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}
	if run.Request.Goal != domain.GoalPRReady || run.Status != domain.RunWaiting || run.WaitReason != "remote_integration" || run.CancelRequested || run.Version != c.ExpectedRunVersion {
		return result, domain.ErrConflict
	}
	observation := domain.CheckCoverageCommand(c)
	observation.CommandID = "ready-preflight:" + rand.Text()
	coverage, err := s.ObserveServerChecks(ctx, id, actor, observation)
	if err != nil {
		return result, err
	}
	if !prReadyCoverage(coverage) {
		return result, domain.ErrConflict
	}
	err = s.store.Transact(ctx, func(tx ports.StateTx) error {
		current, err := tx.ReadRun(ctx, id)
		if err != nil {
			return err
		}
		if current.Version != run.Version || current.CancelRequested || current.Status != domain.RunWaiting || current.WaitReason != "remote_integration" {
			return domain.ErrConflict
		}
		valid, err := checkCoverageBasisCurrent(ctx, tx, coverage)
		if err != nil {
			return err
		}
		if !valid {
			return domain.ErrConflict
		}
		if _, err := syncedGoalProof(ctx, tx, current); err != nil {
			return err
		}
		if unsafe, err := tx.HasUnsafeEffects(ctx, id); err != nil {
			return err
		} else if unsafe {
			return domain.ErrConflict
		}
		raw, err := domain.EncodeStrict(prReadyReceipt{Command: c, Coverage: coverage})
		if err != nil {
			return err
		}
		if err := tx.InsertEffect(ctx, domain.Effect{ID: domain.EffectID(readyKey(id)), RunID: id, Kind: "pr_ready", Key: readyKey(id), State: "succeeded", Payload: string(raw), CreatedAt: s.now().UnixMilli()}); err != nil {
			return err
		}
		result, err = activateRemoteCompletion(ctx, tx, current, s.now().UnixMilli())
		return err
	})
	return result, err
}
func activateRemoteCompletion(ctx context.Context, tx ports.StateTx, run domain.Run, now int64) (domain.Run, error) {
	facts := domain.TransitionFacts{WaitResolved: true, PlanReady: true, ExecutionStopped: true, ExecutionCleanupComplete: true}
	if err := domain.CheckRunTransition(run.Status, domain.RunActive, facts); err != nil {
		return run, err
	}
	run.Status, run.WaitReason = domain.RunActive, ""
	if err := tx.CASRun(ctx, run, run.Version); err != nil {
		return run, err
	}
	run.Version++
	return run, tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "run.remote_goal_confirmed", EntityID: string(run.ID), CreatedAt: now})
}
func (x *terminalSnapshot) resolveRemoteGoal(ctx context.Context, tx ports.StateTx) error {
	if x.run.Request.Goal == domain.GoalMerged {
		proof, err := readConfirmedRemoteMerge(ctx, tx, x.run.ID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(proof.Link.Candidate, x.candidates[len(x.candidates)-1]) || proof.Link.PlanRevision != x.run.PlanRevision {
			return domain.ErrConflict
		}
		x.remoteMerge = &proof
	} else {
		ready, err := readReady(ctx, tx, x.run.ID)
		if err != nil {
			return err
		}
		sync, err := syncedGoalProof(ctx, tx, x.run)
		if err != nil {
			return err
		}
		policy, err := tx.ReadIntegrationPolicy(ctx, domain.IntegrationPolicyQuery{ProjectID: x.run.Request.ProjectID, RemoteID: ready.Coverage.Command.RemoteID})
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(ready.Coverage.Link.Candidate, x.candidates[len(x.candidates)-1]) || !reflect.DeepEqual(policy, ready.Coverage.Policy) {
			return domain.ErrConflict
		}
		x.ready, x.sync = &ready, &sync
	}
	x.status = domain.RunDone
	return nil
}
func (d *RunDriver) advanceRemoteWait(ctx context.Context, run domain.Run, recovering bool) error {
	if d.drivers.Sync == nil || d.drivers.PRCreation == nil || d.drivers.Acceptance == nil || d.drivers.PRMerge == nil {
		return domain.ErrUnsupported
	}
	for _, advance := range []func(context.Context, domain.RunID, bool) error{d.drivers.Sync.Advance, d.drivers.PRCreation.Advance, d.drivers.Acceptance.Advance, d.drivers.PRMerge.Advance} {
		if recovering {
			if err := advance(ctx, run.ID, true); err != nil {
				return err
			}
		}
		if err := advance(ctx, run.ID, false); err != nil {
			return err
		}
	}
	current, err := d.service.store.ReadRun(ctx, run.ID)
	if err != nil {
		return err
	}
	if current.Status == domain.RunActive || current.Status == domain.RunStopping {
		_, err = d.service.FinishRun(ctx, run.ID)
	}
	return err
}

func prReadyCoverage(c domain.CheckCoverageReceipt) bool {
	return c.Valid() && c.RequirementsSatisfied && c.PRAfter != nil && !c.PRAfter.Draft && c.Server != nil && c.Server.Protection.BaselineAssessment != nil && c.Server.Protection.BaselineAssessment.Status == "confirmed"
}
