// Package localexec translates immutable harness inputs to one fresh Codex CLI
// process. Workflow, budget, acceptance and retry decisions stay in the kernel.
package localexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type Process interface {
	RemoveOperation(context.Context, string, process.Handle) error
	ObserveOperationRemoved(context.Context, string, process.Handle) error
	Start(context.Context, process.Spec) (process.StartResult, error)
	Lookup(context.Context, string) (process.Handle, error)
	RecoverIdentity(context.Context, string, process.Handle) (process.Handle, error)
	Observe(context.Context, process.Handle) (process.Observation, error)
	Stop(context.Context, process.Handle, time.Duration) (process.Observation, error)
	Collect(context.Context, process.Handle) (process.Output, error)
}
type Source interface {
	Inspect(context.Context, domain.Resource) (gitadapter.Snapshot, error)
}
type Config struct {
	UsagePath            string
	IsolatedCommitRepo   string
	ApproveGuideSubmit   bool
	ObservedConditionsV1 bool
	ManagedMCP           bool
	Executable, Version  string
	Models, Efforts, Env []string
}
type Executor struct {
	onFrame     func(domain.RunID, domain.AttemptID, string, domain.ExecutionUsage)
	mcpEndpoint atomic.Pointer[string]
	root        *os.Root
	path        string
	process     Process
	source      Source
	evidence    ports.EvidenceStore
	config      Config
}

func Open(path string, p Process, source Source, evidence ports.EvidenceStore, config Config) (*Executor, error) {
	if !filepath.IsAbs(path) || !filepath.IsAbs(config.Executable) || config.Version == "" || len(config.Models) == 0 || len(config.Efforts) == 0 || p == nil || evidence == nil {
		return nil, domain.ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, v := range config.Env {
		key, _, ok := strings.Cut(v, "=")
		if !ok || key == "" || strings.ContainsAny(v, "\x00") || strings.HasPrefix(key, "RD_") || seen[key] {
			return nil, domain.ErrInvalidRequest
		}
		seen[key] = true
	}
	config.Env, config.Models, config.Efforts = slices.Clone(config.Env), slices.Clone(config.Models), slices.Clone(config.Efforts)
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(canonical)
	if err != nil {
		return nil, err
	}
	return &Executor{root: root, path: canonical, process: p, source: source, evidence: evidence, config: config}, nil
}
func (e *Executor) Close() error { return e.root.Close() }
func (e *Executor) Capability() domain.ExecutorCapability {
	return domain.ExecutorCapability{Adapter: "local", Version: e.config.Version, Models: slices.Clone(e.config.Models), Efforts: slices.Clone(e.config.Efforts), ReportSchemas: []string{"worker-v2", "evaluation-v2", "plan-v1"}, FreshSession: true, ManagedMCP: e.config.ManagedMCP}
}
func operationID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
func validIdentity(id domain.ExecutionIdentity) bool {
	return id.AttemptID != "" && len(id.OperationKey) <= 256 && id.OperationKey == "attempt:"+string(id.AttemptID)
}
func (e *Executor) DescribeRuntime(r domain.StartRequest) (domain.RuntimeSpec, error) {
	if !validIdentity(domain.ExecutionIdentity{AttemptID: r.AttemptID, OperationKey: r.OperationKey}) {
		return domain.RuntimeSpec{}, domain.ErrInvalidRequest
	}
	return domain.RuntimeSpec{AttemptID: r.AttemptID, Adapter: "local", OperationKey: r.OperationKey, Path: filepath.Join(e.path, operationID(r.OperationKey))}, nil
}
func (e *Executor) Start(ctx context.Context, request domain.StartRequest) (domain.StartObservation, error) {
	notStarted := domain.StartObservation{Outcome: "not_started"}
	if !validIdentity(domain.ExecutionIdentity{AttemptID: request.AttemptID, OperationKey: request.OperationKey}) {
		return notStarted, domain.ErrInvalidRequest
	}
	if _, err := e.root.Lstat("retired/" + operationID(request.OperationKey) + ".json"); !errors.Is(err, os.ErrNotExist) {
		return domain.StartObservation{Outcome: "unknown"}, errors.Join(domain.ErrConflict, err)
	}
	if _, err := e.root.Lstat(operationID(request.OperationKey)); !errors.Is(err, os.ErrNotExist) {
		return domain.StartObservation{Outcome: "unknown"}, errors.Join(domain.ErrConflict, err)
	}
	input, err := e.input(ctx, request)
	if err != nil {
		return notStarted, err
	}
	sandbox, err := e.sandboxArgs(request)
	if err != nil {
		return notStarted, err
	}
	r, err := e.prepare(ctx, request, input)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return domain.StartObservation{Outcome: "unknown"}, domain.ErrConflict
		}
		return notStarted, err
	}
	deadline := time.UnixMilli(request.Deadline)
	if remaining := time.Now().Add(time.Duration(input.Manifest.Requested.TimeoutMillis) * time.Millisecond); remaining.Before(deadline) {
		deadline = remaining
	}
	timeout := time.Until(deadline)
	if timeout <= 0 {
		return notStarted, context.DeadlineExceeded
	}
	args := e.arguments(request, input.Manifest.Requested, r, sandbox)
	env := append(slices.Clone(e.config.Env), "RD_ATTEMPT_TOKEN="+request.Token)
	started, err := e.process.Start(ctx, process.Spec{ObserveStdout: e.stream(request), OperationKey: request.OperationKey, Executable: e.config.Executable, CWD: r.CWD, Args: args, Env: env, Stdin: input.Prompt, Timeout: timeout, MaxOutputBytes: 1 << 20})
	return domain.StartObservation{Outcome: started.Outcome, Handle: handle(started.Handle)}, err
}
func (e *Executor) input(ctx context.Context, r domain.StartRequest) (contextassembly.PreparedInput, error) {
	var empty contextassembly.PreparedInput
	if r.Runtime == nil || r.Runtime.Runtime == nil || !r.Runtime.Runtime.Valid() || r.Runtime.ID != "execution:"+string(r.AttemptID) || r.Runtime.OwnerRunID != r.RunID || r.Runtime.Kind != "local_execution" || r.Runtime.Ownership != "exclusive" || r.Runtime.CleanupPhase != "post_run" || r.Runtime.State != "creating" {
		return empty, domain.ErrUnauthorized
	}
	expected, err := e.DescribeRuntime(r)
	if err != nil {
		return empty, err
	}
	expected.OwnerToken = r.Runtime.Runtime.OwnerToken
	if expected != *r.Runtime.Runtime {
		return empty, domain.ErrConflict
	}
	if !validIdentity(domain.ExecutionIdentity{AttemptID: r.AttemptID, OperationKey: r.OperationKey}) || !r.Input.Valid() || r.InputRef != r.Input.ID || r.Token == "" || r.SessionPolicy != "fresh" || r.Deadline <= time.Now().UnixMilli() {
		return empty, domain.ErrInvalidRequest
	}
	input, err := contextassembly.Load(ctx, e.evidence, r.Input, e.Capability())
	if err != nil {
		return empty, err
	}
	b := input.Manifest.Binding
	if b == nil || *b != r.Binding || b.RunID != r.RunID || b.Role != r.Role || b.Purpose != r.Purpose || (r.Mutable && (input.Manifest.Requested.Mode != "work" || b.WorkspaceID == "")) {
		return empty, domain.ErrConflict
	}
	if !e.mcpReady(input.Manifest.Requested) {
		return empty, domain.ErrUnsupported
	}
	return input, nil
}
func (e *Executor) arguments(r domain.StartRequest, policy domain.RolePolicy, record executionRecord, sandbox []string) []string {
	base := filepath.Join(e.path, operationID(r.OperationKey))
	args := []string{"exec", "--ephemeral", "--ignore-user-config", "--json", "--color", "never", "-m", policy.Model, "-c", "model_reasoning_effort=" + strconv.Quote(policy.Effort), "--output-schema", filepath.Join(base, "schema.json"), "-o", filepath.Join(base, "report.json"), "-C", record.CWD}
	args = append(args, sandbox...)
	if policy.RequireMCP {
		if e.config.ApproveGuideSubmit {
			args = append(args, "-c", `mcp_servers.rd_harness.enabled_tools=["rd_guide","rd_read","rd_submit"]`, "-c", `mcp_servers.rd_harness.tools.rd_guide.approval_mode="approve"`, "-c", `mcp_servers.rd_harness.tools.rd_read.approval_mode="approve"`, "-c", `mcp_servers.rd_harness.tools.rd_submit.approval_mode="approve"`)
		}
		// The immutable endpoint was checked before runtime preparation; bearer
		// values are environment-only, never argv or a persisted config file.
		endpoint := e.mcpEndpoint.Load()
		args = append(args, "-c", "mcp_servers.rd_harness.url="+strconv.Quote(*endpoint), "-c", `mcp_servers.rd_harness.bearer_token_env_var="RD_ATTEMPT_TOKEN"`, "-c", "mcp_servers.rd_harness.required=true")
	}
	if r.Resource == nil {
		args = append(args, "--skip-git-repo-check")
	}
	return append(args, "-")
}
func handle(h process.Handle) domain.ExecutionHandle {
	return domain.ExecutionHandle{Adapter: "local", PID: h.PID, GroupID: h.GroupID, StartIdentity: h.StartIdentity}
}

func (e *Executor) UsageDrain(mutable bool) time.Duration {
	if !e.config.ManagedMCP || (mutable && e.config.IsolatedCommitRepo == "") {
		return 0
	}
	return 30 * time.Second
}
