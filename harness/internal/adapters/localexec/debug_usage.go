package localexec

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"unicode/utf8"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// The debug copy is never an authority for metering or accepting a result.
type usageCopy struct {
	Call      string            `json:"call_id"`
	Role      string            `json:"role"`
	Model     string            `json:"requested_model"`
	Effort    string            `json:"requested_effort"`
	Input     string            `json:"stdin"`
	Hash      string            `json:"stdin_sha256"`
	Frames    []string          `json:"turn_completed_jsonl"`
	Tokens    domain.Tokens     `json:"tokens"`
	Elapsed   domain.KnownInt64 `json:"elapsed_millis"`
	ExitKnown bool              `json:"exit_known"`
	ExitCode  int               `json:"exit_code"`
	Truncated bool              `json:"truncated"`
	TimedOut  bool              `json:"timed_out"`
}

func (e *Executor) recordAttemptUsage(ctx context.Context, r executionRecord, out process.Output, u domain.ExecutionUsage) {
	input, err := e.evidence.Read(ctx, r.Stdin)
	if err != nil || domain.Digest(input) != r.Stdin.Hash {
		slog.Warn("debug usage input unavailable", "id", operationID(r.OperationKey))
		return
	}
	recordUsage(e.config.UsagePath, r.OperationKey, r.Requested, input, out, u)
}

func recordUsage(path, key string, p domain.RolePolicy, input []byte, out process.Output, u domain.ExecutionUsage) {
	if path == "" {
		return
	}
	data := usageCopy{Call: key, Role: p.Role, Model: p.Model, Effort: p.Effort, Input: string(input), Hash: domain.Digest(input), Tokens: domain.Meter(u), Elapsed: u.ElapsedMillis, ExitKnown: out.ExitKnown, ExitCode: out.ExitCode, Truncated: out.Truncated, TimedOut: out.TimedOut, Frames: []string{}}
	// Keep original line endings and provider extensions. Never copy stderr,
	// tool transcripts, credentials from the environment or other event types.
	for line := range bytes.Lines(out.Stdout) {
		var event struct {
			Type string `json:"type"`
		}
		if utf8.Valid(line) && json.Unmarshal(line, &event) == nil && event.Type == "turn.completed" {
			data.Frames = append(data.Frames, string(line))
		}
	}
	if !utf8.Valid(input) || publishUsage(path, operationID(key)+".json", data) != nil {
		slog.Warn("debug usage copy unavailable", "id", operationID(key))
	}
}

func privateUsageRoot(path string) (*os.Root, error) {
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, os.ErrPermission
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		return nil, errors.Join(os.ErrPermission, root.Close())
	}
	return root, nil
}

func publishUsage(path, name string, data usageCopy) (result error) {
	root, err := privateUsageRoot(path)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, root.Close()) }()
	tmp := "." + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, root.Remove(tmp)) }()
	err = json.NewEncoder(f).Encode(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	// Re-collection after a restart must not replace a previous observation.
	if err = root.Link(tmp, name); errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}
