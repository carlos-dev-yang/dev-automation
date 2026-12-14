//go:build darwin

package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

// This is a diagnostic experiment, not a relaxation of TC-02 acceptance.
// Missing totals reproduce a readiness defect under the user's required-usage
// contract. Synthetic counters measure transport fidelity, never model billing.
func TestManagedMCPUsageEmissionBoundary(t *testing.T) {
	const invocation = `exec "$HARNESS_PROVIDER_HELPER" "$@"`
	const frame = `printf '%s\n' '{"type":"turn.completed","usage":{"input_tokens":13,"output_tokens":7}}'`
	for _, mode := range []string{"current", "before_submit", "after_submit_delayed"} {
		t.Run(mode, func(t *testing.T) {
			var stateDir string
			runAutomaticScenarioWithSetup(t, "inquiry", true, false, false, "", func(config *RuntimeConfig, _ string) {
				stateDir = config.StateDir
				config.Debug = true
				config.RecordUsageRaw = mode != "current"
				config.UsageFolder = "probe"
				script, err := os.ReadFile(config.Provider.Executable)
				if err != nil {
					t.Fatal(err)
				}
				replacement := invocation
				switch mode {
				case "before_submit":
					replacement = frame + "\n" + invocation
				case "after_submit_delayed":
					// A provider that can publish its final total only after the
					// submitted report returns. The daemon should stop it first.
					replacement = `"$HARNESS_PROVIDER_HELPER" "$@"` + "\nprintf '%s\\n' 'awaiting-final-usage' >&2\nsleep 30\n" + frame
				}
				if bytes.Count(script, []byte(invocation)) != 1 {
					t.Fatal("provider launch boundary changed")
				}
				if err := os.WriteFile(config.Provider.Executable, bytes.Replace(script, []byte(invocation), []byte(replacement), 1), 0700); err != nil {
					t.Fatal(err)
				}
			})
			inspectUsageProbe(t, stateDir, mode)
		})
	}
}

func inspectUsageProbe(t *testing.T, stateDir, mode string) {
	t.Helper()
	ctx := t.Context()
	state, err := sqlite.Open(ctx, filepath.Join(stateDir, "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	fs, err := evidencefs.Open(filepath.Join(stateDir, "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	var run domain.Run
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		run, err = tx.FindIntake(ctx, (domain.IntakeRequest{Source: "cli", ProjectID: "project"}).Scope(), "request-1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	attempts, err := state.Attempts(ctx, run.ID)
	if err != nil || len(attempts) != 1 {
		t.Fatal(attempts, err)
	}
	a := attempts[0]
	var ref domain.ArtifactRef
	var receipt domain.Receipt
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		ref, err = tx.ReadArtifact(ctx, a.TranscriptRef)
		if err != nil {
			return err
		}
		receipt, err = tx.SubmissionForAttempt(ctx, a.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := fs.Read(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	var transcript domain.ExecutionTranscript
	if err := json.Unmarshal(raw, &transcript); err != nil {
		t.Fatal(err)
	}
	checkUsageCopy(t, stateDir, mode, transcript)
	t.Logf("mode=%s run=%s status=%s attempt=%s receipt=%s stdout_bytes=%d stdout=%q stderr=%q exit_known=%t exit=%d truncated=%t timed_out=%t usage=%+v transcript=%s", mode, run.ID, run.Status, a.ID, receipt.ID, len(transcript.Stdout), transcript.Stdout, transcript.Stderr, transcript.ExitKnown, transcript.ExitCode, transcript.Truncated, transcript.TimedOut, a.Usage, ref.ID)
	if dir := os.Getenv("HARNESS_USAGE_PROBE_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, mode+".transcript.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if run.Status != domain.RunDone || !a.CleanupComplete || !a.TokenRevoked || receipt.ID != "mcp-worker-result" || a.Usage != transcript.Usage {
		t.Fatal("measurement missed receipt/collection boundary")
	}
	if mode == "before_submit" {
		if !a.Usage.InputTokens.Known || a.Usage.InputTokens.Value != 13 || !a.Usage.OutputTokens.Known || a.Usage.OutputTokens.Value != 7 {
			t.Fatal("emitted totals lost", a.Usage)
		}
	} else if len(transcript.Stdout) != 0 || a.Usage.InputTokens.Known || a.Usage.OutputTokens.Known {
		t.Fatal("unexpected emitted or invented total", a.Usage)
	}
	if mode == "after_submit_delayed" && (!transcript.ExitKnown || transcript.ExitCode == 0 || transcript.TimedOut) {
		t.Fatal("delayed producer was not stopped by submission", transcript.ExitCode, transcript.TimedOut)
	}
}

func checkUsageCopy(t *testing.T, dir, mode string, tr domain.ExecutionTranscript) {
	t.Helper()
	folder := filepath.Join(dir, "debug-probe")
	files, err := os.ReadDir(folder)
	if mode == "current" {
		if !os.IsNotExist(err) {
			t.Fatal("unexpected debug output")
		}
		return
	}
	if err != nil || len(files) != 1 {
		t.Fatal(err, len(files))
	}
	raw, err := os.ReadFile(filepath.Join(folder, files[0].Name()))
	var d struct {
		Call   string        `json:"call_id"`
		Input  string        `json:"stdin"`
		Frames []string      `json:"turn_completed_jsonl"`
		Tokens domain.Tokens `json:"tokens"`
	}
	if err != nil || json.Unmarshal(raw, &d) != nil || d.Call != tr.OperationKey || domain.Digest([]byte(d.Input)) != tr.Stdin.Hash {
		t.Fatal("debug input mismatch", err)
	}
	if mode == "before_submit" {
		if len(d.Frames) != 1 || d.Frames[0] != string(tr.Stdout) || d.Tokens.Input == nil || *d.Tokens.Input != 13 {
			t.Fatal("usage not preserved")
		}
	} else if len(d.Frames) != 0 || d.Tokens.Input != nil {
		t.Fatal("invented usage")
	}
}
