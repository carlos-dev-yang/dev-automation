// Package artifactcheck runs bounded native checks on immutable artifacts. It
// has no process, Git, network, or model execution capability.
package artifactcheck

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
	"reflect"
)

func BlueprintSpec() domain.CheckSpec {
	sum := sha256.Sum256([]byte("harness.blueprint:blueprint-v1:bounded-schema-graph-scope-v1"))
	return domain.CheckSpec{ID: "blueprint-schema", Version: "1", Command: "harness.blueprint", Args: []string{}, TimeoutMillis: 1000, Required: true, DefinitionHash: hex.EncodeToString(sum[:])}
}

type Runner struct{ store ports.EvidenceStore }

func New(store ports.EvidenceStore) *Runner { return &Runner{store: store} }
func (r *Runner) Execute(ctx context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	return r.check(ctx, req)
}

// Recover recomputes the same fixed input of this bounded pure check;
// it cannot start an external effect or allocate another Attempt.
func (r *Runner) Recover(ctx context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	return r.check(ctx, req)
}
func (r *Runner) check(ctx context.Context, req domain.CheckExecution) (domain.CheckResult, error) {
	var empty domain.CheckResult
	if err := r.Validate(req); err != nil {
		return empty, err
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	verdict, reason := domain.Pass, "blueprint_structure_valid"
	layout := workflow.BlueprintLayout{}
	raw, err := r.store.Read(ctx, req.Blueprint.Body)
	if err != nil {
		verdict, reason = domain.Error, "blueprint_body_unavailable"
	} else {
		_, layout, err = workflow.ParseBlueprint(raw, req.Blueprint.Boundary)
		if err != nil {
			verdict, reason = domain.Fail, "blueprint_contract_invalid"
		}
	}
	if err != nil && !errors.Is(err, domain.ErrInvalidRequest) && verdict != domain.Error {
		return empty, err
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	diagnostic := ""
	if err != nil {
		diagnostic = err.Error()
	}
	output, err := domain.EncodeStrict(struct {
		OperationKey   string                   `json:"operation_key"`
		Target         domain.Target            `json:"target"`
		DefinitionHash string                   `json:"definition_hash"`
		Boundary       domain.BlueprintBoundary `json:"boundary"`
		Verdict        domain.Verdict           `json:"verdict"`
		Reason         string                   `json:"reason"`
		Diagnostic     string                   `json:"diagnostic"`
		SliceOrder     []string                 `json:"slice_order"`
	}{req.OperationKey, req.Target, req.Spec.DefinitionHash, req.Blueprint.Boundary, verdict, reason, diagnostic, layout.SliceOrder})
	if err != nil {
		return empty, err
	}
	staged, err := r.store.Stage(ctx, bytes.NewReader(output), 1<<20)
	if err != nil {
		return empty, err
	}
	ref, err := r.store.Finalize(ctx, staged)
	if err != nil {
		return empty, err
	}
	return domain.CheckResult{ID: req.Spec.ID, Target: req.Target, DefinitionHash: req.Spec.DefinitionHash, Verdict: verdict, Output: ref}, nil
}

// Validate rejects unsupported definitions without issuing external or durable effects.
func (r *Runner) Validate(req domain.CheckExecution) error {
	if r.store == nil || req.AdvisoryID != "" || req.OperationKey == "" || req.BatchID == "" || !reflect.DeepEqual(req.Spec, BlueprintSpec()) || req.Blueprint == nil || !req.Blueprint.Boundary.Valid() || !req.Target.Valid() || req.Target.Kind != domain.TargetArtifact || req.Target.Artifact.ID != req.Blueprint.Body.ID || req.Target.Artifact.ContentHash != req.Blueprint.Body.Hash {
		return domain.ErrUnsupported
	}
	return nil
}
