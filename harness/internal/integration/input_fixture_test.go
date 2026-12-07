package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// These lifecycle tests simulate the input-provider port, like AgentExecutor.
// Actual snapshot/prompt/filesystem integrity is tested by contextassembly and skillset.
// Production Service without an explicit provider cannot allocate execution.
type fixtureInputs struct{}

func (fixtureInputs) Prepare(_ context.Context, scope domain.InputScope) (domain.ReadyInput, error) {
	raw, err := json.Marshal(scope)
	if err != nil {
		return domain.ReadyInput{}, err
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	return domain.ReadyInput{Manifest: domain.ArtifactRef{ID: "sha256:" + hash, Hash: hash, Size: int64(len(raw))}, TimeoutMillis: scope.Step.Spec.TimeoutMillis}, nil
}
func (fixtureInputs) Verify(_ context.Context, ref domain.ArtifactRef) error {
	if !ref.Valid() {
		return domain.ErrEvidenceUnavailable
	}
	return nil
}
func testService(store ports.StateStore, options ...kernel.Option) *kernel.Service {
	configured := append([]kernel.Option{kernel.WithExecutionInputs(fixtureInputs{})}, options...)
	return kernel.New(store, configured...)
}

func (fixtureInputs) ValidatePlan(context.Context, domain.Run, domain.Plan) error { return nil }
