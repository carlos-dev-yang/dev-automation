package kernel

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"path/filepath"
)

type PlanningDriver struct {
	service  *Service
	builder  ports.PlanBuilder
	resolver ports.StableSourceResolver
}

func NewPlanningDriver(service *Service, builder ports.PlanBuilder, resolver ports.StableSourceResolver) *PlanningDriver {
	return &PlanningDriver{service, builder, resolver}
}
func (d *PlanningDriver) Advance(ctx context.Context, id domain.RunID) error {
	run, err := d.service.store.ReadRun(ctx, id)
	if err != nil {
		return err
	}
	if run.Status != domain.RunPlanning || run.CancelRequested {
		return domain.ErrConflict
	}
	if d.builder == nil || !d.builder.Supports(run) {
		return d.service.suspendUnstarted(ctx, run, "unsupported_workflow", domain.ErrUnsupported.Error())
	}
	if d.resolver == nil {
		return domain.ErrUnsupported
	}
	if run.Request.Goal != domain.GoalAnswer {
		return d.advanceWorktree(ctx, run)
	}
	key := fmt.Sprintf("prepare-stable:%s:%d", run.ID, run.PlanRevision)
	var effect domain.Effect
	err = d.service.store.Transact(ctx, func(tx ports.StateTx) error { var e error; effect, e = tx.ReadEffectByKey(ctx, key); return e })
	if err == nil {
		switch effect.State {
		case "succeeded":
			return d.activate(ctx, run)
		case "cancelled":
			return d.service.suspendUnstarted(ctx, run, "evidence_unavailable", domain.ErrEvidenceUnavailable.Error())
		default:
			return nil // lifecycle driver observes the existing intent; no duplicate preparation.
		}
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	project, err := d.service.store.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return err
	}
	owner := rand.Text()
	existing, err := d.service.store.ReadResource(ctx, "stable:"+project.ID)
	if err == nil {
		if existing.Kind != "stable_view" || existing.StableView == nil {
			return domain.ErrConflict
		}
		w, err := d.service.store.ReadWorkspace(ctx, existing.WorkspaceID)
		if err != nil {
			return err
		}
		if w.Reservation == "blocked" && w.OwnerRunID != "" {
			return d.service.store.Transact(ctx, func(tx ports.StateTx) error {
				owner, err := tx.ReadRun(ctx, w.OwnerRunID)
				if err != nil || owner.Status != domain.RunCancelled {
					return err
				}
				return tx.ReleaseStableReservations(ctx, owner.ID)
			})
		}
		if w.Reservation != "free" {
			return nil
		} // queued against the common reservation, no repeated Git probe.
		owner = existing.StableView.Spec.OwnerToken
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	oid, err := d.resolver.ResolveStableCommit(ctx, project)
	if err != nil {
		return err
	}
	spec := domain.StableViewSpec{ProjectID: project.ID, RepoID: project.RepoID, RepoPath: project.RepoPath, CommonDir: project.CommonDir, Path: domain.StableViewPath(project.WorkspaceRoot, project.ID), StableRef: project.StableRef, OID: oid, OwnerToken: owner}
	_, err = d.service.PrepareStableView(ctx, run.ID, run.Request.Actor, spec)
	return err
}

func (d *PlanningDriver) advanceWorktree(ctx context.Context, run domain.Run) error {
	resource, err := d.service.store.ReadResource(ctx, "workspace:"+string(run.ID))
	if err == nil {
		if resource.OwnerRunID != run.ID || resource.Kind != "worktree" {
			return domain.ErrConflict
		}
		switch resource.State {
		case "present":
			if !currentExploration(run, resource.Worktree.BaseOID) {
				return d.service.suspendUnstarted(ctx, run, "evidence_unavailable", "scope_source_changed")
			}

			plan, err := d.builder.ProposePlan(ctx, run, resource.WorkspaceID, domain.SourceBinding{})
			if reason := planningWaitReason(err); reason != "" {
				return d.service.suspendUnstarted(ctx, run, reason, planningWaitCode(err))
			}
			if err != nil {
				return err
			}
			_, err = d.service.SetPlan(ctx, run.ID, run.Request.Actor, run.Version, plan)
			return err
		case "planned", "creating", "unknown":
			return nil
		default:
			return domain.ErrConflict
		}
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	project, err := d.service.store.ReadProject(ctx, run.Request.ProjectID)
	if err != nil {
		return err
	}
	oid, err := d.resolver.ResolveStableCommit(ctx, project)
	if err != nil {
		return err
	}

	if !currentExploration(run, oid) {
		return d.service.suspendUnstarted(ctx, run, "evidence_unavailable", "scope_source_changed")
	}
	spec := domain.WorktreeSpec{RepoPath: project.RepoPath, CommonDir: project.CommonDir, Path: filepath.Join(project.WorkspaceRoot, "trees", string(run.ID)), BaseOID: oid, Branch: "refs/heads/codex/" + string(run.ID), OwnerToken: rand.Text()}
	_, err = d.service.PrepareWorktree(ctx, run.ID, run.Request.Actor, spec)
	return err
}
func (d *PlanningDriver) activate(ctx context.Context, run domain.Run) error {
	source, err := d.service.PreparedSource(ctx, run.ID)
	if err != nil {
		return err
	}
	plan, err := d.builder.ProposePlan(ctx, run, domain.WorkspaceID("stable:"+run.Request.ProjectID), source)
	if reason := planningWaitReason(err); reason != "" {
		return d.service.suspendUnstarted(ctx, run, reason, planningWaitCode(err))
	}
	if err != nil {
		return err
	}
	_, err = d.service.SetPlan(ctx, run.ID, run.Request.Actor, run.Version, plan)
	return err
}
func (s *Service) suspendUnstarted(ctx context.Context, expected domain.Run, reason, code string) error {
	return s.store.Transact(ctx, func(tx ports.StateTx) error {
		run, err := tx.ReadRun(ctx, expected.ID)
		if err != nil {
			return err
		}
		if run.Version != expected.Version || (run.Status != domain.RunPlanning && run.Status != domain.RunActive) || run.CancelRequested {
			return domain.ErrConflict
		}
		attempts, err := tx.Attempts(ctx, run.ID)
		if err != nil {
			return err
		}
		if len(attempts) != 0 {
			return domain.ErrConflict
		}
		unsafe, err := tx.HasUnsafeEffects(ctx, run.ID)
		if err != nil {
			return err
		}
		if unsafe {
			return domain.ErrConflict
		}
		if err := domain.CheckRunTransition(run.Status, domain.RunWaiting, domain.TransitionFacts{WaitReason: reason}); err != nil {
			return err
		}
		run.Status = domain.RunWaiting
		run.WaitReason = reason
		if err := tx.CASRun(ctx, run, run.Version); err != nil {
			return err
		}
		if err := tx.ReleaseStableReservations(ctx, run.ID); err != nil {
			return err
		}
		raw, err := domain.EncodeStrict(struct {
			Reason string `json:"reason"`
			Code   string `json:"code"`
		}{reason, code})
		if err != nil {
			return err
		}
		return tx.AppendEvent(ctx, domain.Event{RunID: run.ID, Kind: "planning.suspended", EntityID: string(run.ID), Payload: string(raw), CreatedAt: s.now().UnixMilli()})
	})
}

func planningWaitReason(err error) string {
	switch {
	case errors.Is(err, domain.ErrSkillReviewRequired):
		return "skill_review"
	case errors.Is(err, domain.ErrRecoveryExhausted):
		return "recovery_limit"
	case errors.Is(err, domain.ErrInputBudget), errors.Is(err, domain.ErrBudgetExhausted):
		return "budget"
	case errors.Is(err, domain.ErrUnsupported), errors.Is(err, domain.ErrInvalidRequest):
		return "unsupported_workflow"
	case errors.Is(err, domain.ErrEvidenceUnavailable), errors.Is(err, domain.ErrNotFound):
		return "evidence_unavailable"
	default:
		return ""
	}
}

func planningWaitCode(err error) string {
	if errors.Is(err, errCorrectionRisk) {
		return "correction_requires_risk_review"
	}
	if errors.Is(err, domain.ErrRecoveryExhausted) {
		return domain.ErrRecoveryExhausted.Error()
	}
	if errors.Is(err, domain.ErrInputBudget) {
		return domain.ErrInputBudget.Error()
	}
	return planningWaitReason(err)
}
