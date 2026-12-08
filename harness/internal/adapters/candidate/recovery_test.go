package candidate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

type recoveryChanges struct {
	base      string
	rewritten bool
}

func (s *recoveryChanges) ChangedPaths(_ context.Context, _, base, _ string) ([]string, error) {
	s.base = base
	if s.rewritten {
		return nil, domain.ErrConflict
	}
	if base == "failed" || base == "accepted" {
		return []string{"allowed.go"}, nil
	}
	return []string{"earlier.go", "allowed.go"}, nil
}

// A synthetic immutable contract isolates the collector's authority/delta
// boundary. Production compilation is covered in planning/recovery_test.go.
func recoveryCapture(t *testing.T, mode string) (*evidencefs.Store, domain.CandidateCapture) {
	t.Helper()
	fs, r := fixture(t, true)
	ctx := context.Background()
	loaded, err := contextassembly.LoadStored(ctx, fs, r.Input)
	if err != nil {
		t.Fatal(err)
	}
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(loaded.Contract, &contract); err != nil {
		t.Fatal(err)
	}
	ref := save(t, fs, "fixed historical proof")
	public := func(id string) domain.PlanningContext {
		return domain.PlanningContext{Body: ref, Candidate: domain.Candidate{StepID: domain.StepID(id), AttemptID: domain.AttemptID(id), PlanRevision: 1, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: ref.ID, ContentHash: ref.Hash}}}}
	}
	development := &domain.DevelopmentSource{PlanningSnapshot: ref, Frame: public("frame"), Blueprint: public("blueprint"), GateBatchID: "gate0", GateBatchVersion: 1}
	failed := domain.GateFailure{RunID: r.Run.ID, StepID: "failed-step", StepName: "final", PlanRevision: 2, BatchID: "failed-batch", BatchVersion: 1, Result: domain.EvaluationResult{Result: domain.Fail}, Checks: []domain.CheckResult{}, Candidate: domain.Candidate{StepID: "failed-step", AttemptID: "old-worker", PlanRevision: 2, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: r.Run.Request.RepoID, OID: "failed"}}}}
	if mode == "foreign_repo" {
		failed.Candidate.Target.Commit.RepoID = "other-repo"
	}
	if mode == "foreign_generation" {
		failed.Candidate.Generation++
	}
	recovery := &domain.DevelopmentRecoverySource{ParentSnapshot: ref, ParentRevision: 2, Sequence: 1, OriginStep: "final", ExecutedThrough: "final", Failure: failed}
	r.Run.PlanRevision, r.Step.PlanRevision, r.Attempt.PlanRevision = 3, 3, 3
	r.Plan.Workflow, r.Plan.Phase = "dev-feature", "execution"
	r.Plan.Development, r.Plan.Recovery = development, recovery
	r.Step.Spec.Name = "recovery:final"
	if mode == "later_slice" || mode == "later_missing_progress" {
		r.Step.Ordinal = 1
		r.Step.Spec.Name = "slice:later"
		if mode == "later_slice" {
			r.Progress = &domain.Candidate{StepID: "repaired", AttemptID: "repair-worker", PlanRevision: 3, Generation: 1, Manifest: ref, Report: ref, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: r.Run.Request.RepoID, OID: "accepted"}}}
		}
	}
	contract.PlanRevision = 3
	contract.Workflow = "dev-feature"
	contract.Development, contract.Recovery = development, recovery
	loaded.Manifest.Binding.PlanRevision = 3
	bundle, err := skillset.LoadBundle(ctx, fs, loaded.Manifest.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	input, err := fs.Read(ctx, contract.Input)
	if err != nil {
		t.Fatal(err)
	}
	policy := loaded.Manifest.Requested
	r.Input, err = contextassembly.Persist(ctx, fs, contextassembly.Request{Binding: loaded.Manifest.Binding, Contract: contract, Role: policy.Role, Bundle: bundle, Input: input, Progress: r.Progress, Capability: domain.ExecutorCapability{Adapter: policy.Adapter, Version: loaded.Manifest.AdapterVersion, Models: []string{policy.Model}, Efforts: []string{policy.Effort}, ReportSchemas: []string{policy.ReportSchema}, FreshSession: true}})
	if err != nil {
		t.Fatal(err)
	}
	r.Attempt.InputRef = r.Input.ID
	return fs, r
}

func TestRecoveryDeltaUsesBoundFailedBaselineWithoutAcceptingItsQuality(t *testing.T) {
	for _, mode := range []string{"repair", "later_slice", "later_missing_progress", "changed_source", "plan_missing_source", "foreign_repo", "foreign_generation", "rewritten_history"} {
		t.Run(mode, func(t *testing.T) {
			fs, r := recoveryCapture(t, mode)
			if mode == "changed_source" {
				r.Plan.Recovery.Failure.Candidate.Target.Commit.OID = "other"
			}
			if mode == "plan_missing_source" {
				r.Plan.Recovery = nil
			}
			changes := &recoveryChanges{rewritten: mode == "rewritten_history"}
			result, err := candidate.New(fs, &observedSource{}, changes).Capture(context.Background(), r)
			switch mode {
			case "repair", "later_slice":
				want := "failed"
				if mode == "later_slice" {
					want = "accepted"
				}
				if err != nil || !result.OwnershipKnown || !result.Manifest.Valid() || changes.base != want {
					t.Fatal("wrong recovery delta baseline", result, changes.base, err)
				}
				if mode == "repair" && result.Progress != nil {
					t.Fatal("failed candidate promoted to accepted progress", result)
				}
				raw, err := fs.Read(context.Background(), result.Manifest)
				if err != nil {
					t.Fatal(err)
				}
				var manifest map[string]any
				if err := domain.DecodeStrict(raw, &manifest); err != nil {
					t.Fatal(err)
				}
				if manifest["change_base_oid"] != want || manifest["recovery"] == nil {
					t.Fatal("candidate lost explicit recovery proof", manifest)
				}
			case "rewritten_history":
				if err != nil || result.OwnershipKnown {
					t.Fatal("rewritten recovery history accepted", result, err)
				}
			default:
				if !errors.Is(err, domain.ErrConflict) || changes.base != "" {
					t.Fatal("unbound/foreign baseline reached Git comparison", changes.base, err)
				}
			}
		})
	}
}
