package candidate_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

type sliceChanges struct {
	base      string
	rewritten bool
}

func (s *sliceChanges) ChangedPaths(_ context.Context, _, base, _ string) ([]string, error) {
	s.base = base
	if s.rewritten {
		return nil, domain.ErrConflict
	}
	if base == "accepted" {
		return []string{"allowed.go"}, nil
	}
	return []string{"earlier.go", "allowed.go"}, nil
}
func bindProgress(t *testing.T, fs *evidencefs.Store, r *domain.CandidateCapture, p *domain.Candidate) {
	t.Helper()
	ctx := context.Background()
	loaded, err := contextassembly.LoadStored(ctx, fs, r.Input)
	if err != nil {
		t.Fatal(err)
	}
	var contract domain.ExecutionContract
	if err := domain.DecodeStrict(loaded.Contract, &contract); err != nil {
		t.Fatal(err)
	}
	bundle, err := skillset.LoadBundle(ctx, fs, loaded.Manifest.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	input, err := fs.Read(ctx, contract.Input)
	if err != nil {
		t.Fatal(err)
	}
	policy := loaded.Manifest.Requested
	request := contextassembly.Request{Binding: loaded.Manifest.Binding, Contract: contract, Role: policy.Role, Bundle: bundle, Input: input, Progress: p, Capability: domain.ExecutorCapability{Adapter: policy.Adapter, Version: loaded.Manifest.AdapterVersion, Models: []string{policy.Model}, Efforts: []string{policy.Effort}, ReportSchemas: []string{policy.ReportSchema}, FreshSession: true}}
	r.Input, err = contextassembly.Persist(ctx, fs, request)
	if err != nil {
		t.Fatal(err)
	}
	r.Attempt.InputRef = r.Input.ID
}
func TestSliceDeltaUsesFixedAcceptedProgress(t *testing.T) {
	for _, mode := range []string{"accepted", "unbound", "changed_input_base", "rewritten_history", "missing_progress_evidence"} {
		t.Run(mode, func(t *testing.T) {
			fs, r := fixture(t, true)
			p := &domain.Candidate{StepID: "prior", AttemptID: "prior-worker", PlanRevision: 1, Generation: 1, Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "accepted"}}, Manifest: save(t, fs, "previous manifest"), Report: save(t, fs, "previous report")}
			r.Progress = p
			if mode != "unbound" {
				bindProgress(t, fs, &r, p)
			}
			if mode == "changed_input_base" {
				q := *p
				q.Target = domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: "r", OID: "other"}}
				r.Progress = &q
			}
			if mode == "missing_progress_evidence" {
				p.Manifest.Hash = "different"
			}
			changes := &sliceChanges{rewritten: mode == "rewritten_history"}
			result, err := candidate.New(fs, &observedSource{}, changes).Capture(context.Background(), r)
			if mode == "accepted" {
				if err != nil || !result.OwnershipKnown || !result.Manifest.Valid() || changes.base != "accepted" || !reflect.DeepEqual(result.Progress, p) {
					t.Fatalf("lost accepted delta: %+v base=%s err=%v", result, changes.base, err)
				}
				raw, err := fs.Read(context.Background(), result.Manifest)
				if err != nil {
					t.Fatal(err)
				}
				var manifest map[string]any
				if err := domain.DecodeStrict(raw, &manifest); err != nil {
					t.Fatal(err)
				}
				if manifest["change_base_oid"] != "accepted" || manifest["progress"] == nil {
					t.Fatal("candidate lost baseline evidence")
				}
			} else if mode == "rewritten_history" {
				if err != nil || result.OwnershipKnown || !reflect.DeepEqual(result.Progress, p) {
					t.Fatalf("rewritten history must request scope decision, not accept: %+v %v", result, err)
				}
			} else if err == nil || (!errors.Is(err, domain.ErrConflict) && mode == "unbound") {
				t.Fatalf("unbound/stale progress accepted: %s %v", mode, err)
			}
		})
	}
}
