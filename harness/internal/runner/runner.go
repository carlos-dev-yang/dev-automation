package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
)

type CommandResult struct {
	Key        string `json:"key"`
	Command    string `json:"command"`
	ExitCode   int    `json:"exit_code"`
	Status     string `json:"status"` // PASS | FAIL | OPEN_UNVERIFIED
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMs int64  `json:"duration_ms"`
	TimedOut   bool   `json:"timed_out"`
}

type CheckSuiteReport struct {
	ProjectID  string          `json:"project_id"`
	WorkDir    string          `json:"work_dir"`
	AllPassed  bool            `json:"all_passed"`
	Results    []CommandResult `json:"results"`
	FinishedAt time.Time       `json:"finished_at"`
}

type LinkStatus struct {
	LinkPath string
	Target   string
	Status   string // OK | LINKED | DRY_RUN | CONFLICT
	Message  string
}

var ErrLayoutViolation = errors.New("sibling directory layout violation")
var ErrLinkConflict = errors.New("existing path conflict")

// RunProcessGroup executes a subprocess inside its own OS process group (Setpgid=true)
// so timeouts or cancellations terminate the entire child process tree cleanly.
// This is the single authorized subprocess execution boundary (enforced by forbidigo).
func RunProcessGroup(ctx context.Context, workDir, binary string, args []string, stdinText string, extraEnv []string, timeout time.Duration) (string, int, bool, time.Duration, error) {
	start := time.Now()
	runCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.Command(binary, args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	if stdinText != "" {
		cmd.Stdin = strings.NewReader(stdinText)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return stderr.String(), -1, false, time.Since(start), fmt.Errorf("start %s: %w", binary, err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var waitErr error
	timedOut := false
	select {
	case waitErr = <-done:
	case <-runCtx.Done():
		timedOut = errors.Is(runCtx.Err(), context.DeadlineExceeded)
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		waitErr = <-done
	}

	dur := time.Since(start)
	if waitErr == nil && runCtx.Err() == nil {
		return stdout.String(), 0, false, dur, nil
	}

	exitCode := -1
	var ee *exec.ExitError
	if errors.As(waitErr, &ee) {
		exitCode = ee.ExitCode()
	}
	errMsg := strings.TrimSpace(stderr.String())
	if errMsg == "" {
		errMsg = strings.TrimSpace(stdout.String())
	}
	if timedOut {
		return stdout.String(), exitCode, true, dur, fmt.Errorf("%s timed out after %s: %s", binary, timeout, errMsg)
	}
	if waitErr != nil {
		return stdout.String(), exitCode, false, dur, fmt.Errorf("%s exited %d: %s", binary, exitCode, errMsg)
	}
	return stdout.String(), exitCode, false, dur, runCtx.Err()
}

// RunCommandCombined runs a short non-interactive binary command via the runner boundary and returns combined output.
func RunCommandCombined(ctx context.Context, workDir, binary string, args, extraEnv []string, timeout time.Duration) (string, error) {
	runCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(runCtx, binary, args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// RunInteractive executes an interactive TTY command (such as OAuth login) through the runner boundary.
func RunInteractive(ctx context.Context, workDir, binary string, args, extraEnv []string) error {
	cmd := exec.CommandContext(ctx, binary, args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// RunShell executes cmdStr in workDir inside its own process group so timeouts/cancels kill the entire tree.
func RunShell(ctx context.Context, workDir, key, cmdStr string, timeout time.Duration) CommandResult {
	start := time.Now()
	runCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.Command("sh", "-c", cmdStr)
	cmd.Dir = workDir
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	res := CommandResult{
		Key:     key,
		Command: cmdStr,
	}

	if err := cmd.Start(); err != nil {
		res.ExitCode = -1
		res.Status = "FAIL"
		res.Stderr = err.Error()
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-done:
	case <-runCtx.Done():
		res.TimedOut = errors.Is(runCtx.Err(), context.DeadlineExceeded)
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		waitErr = <-done
	}

	res.Stdout = truncateTail(stdout.String(), 16000)
	res.Stderr = truncateTail(stderr.String(), 8000)
	res.DurationMs = time.Since(start).Milliseconds()

	if waitErr == nil && runCtx.Err() == nil {
		res.ExitCode = 0
		res.Status = "PASS"
		return res
	}
	res.Status = "FAIL"
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
	} else {
		res.ExitCode = -1
		if res.Stderr == "" && runCtx.Err() != nil {
			res.Stderr = runCtx.Err().Error()
		}
	}
	return res
}

// RunChecks executes deterministic No-AI commands defined in rd-project.yaml for Golden Set A evidence.
func RunChecks(ctx context.Context, workDir string, pc *config.ProjectConfig, keys []string, timeout time.Duration) CheckSuiteReport {
	if len(keys) == 0 {
		keys = []string{"static_check", "test", "build_check", "e2e"}
	}
	report := CheckSuiteReport{
		ProjectID: pc.ProjectID,
		WorkDir:   workDir,
		AllPassed: true,
	}

	for _, key := range keys {
		cmdStr, ok := pc.Commands[key]
		if !ok || strings.TrimSpace(cmdStr) == "" {
			report.Results = append(report.Results, CommandResult{
				Key:    key,
				Status: "OPEN_UNVERIFIED",
				Stdout: "command not configured in rd-project.yaml",
			})
			continue
		}
		res := RunShell(ctx, workDir, key, cmdStr, timeout)
		if res.Status != "PASS" {
			report.AllPassed = false
		}
		report.Results = append(report.Results, res)
	}
	report.FinishedAt = time.Now().UTC()
	return report
}

// WriteAtomicJSON persists JSON artifacts atomically via temp file + rename.
func WriteAtomicJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomicBytes(path, data)
}

func WriteAtomicBytes(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// EnsureSkillLinks enforces D-12 sibling layout and links .agents/skills and .claude/skills -> ../../dev-automation/skills.
func EnsureSkillLinks(centralRepoDir, projectDir string, dryRun bool) ([]LinkStatus, error) {
	absCentral, err := filepath.Abs(centralRepoDir)
	if err != nil {
		return nil, err
	}
	absProject, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}

	if filepath.Dir(absProject) != filepath.Dir(absCentral) || filepath.Base(absCentral) != "dev-automation" {
		return nil, fmt.Errorf("%w: central repo (%s) and project (%s) must be sibling directories with central folder named 'dev-automation'", ErrLayoutViolation, absCentral, absProject)
	}

	centralSkills := filepath.Join(absCentral, "skills")
	if st, err := os.Stat(centralSkills); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("central skills directory not found: %s", centralSkills)
	}

	targets := []string{
		filepath.Join(absProject, ".agents", "skills"),
		filepath.Join(absProject, ".claude", "skills"),
	}

	type plannedLink struct {
		linkPath  string
		parentDir string
		relTarget string
	}
	var statuses []LinkStatus
	var toCreate []plannedLink
	var hasConflict bool

	for _, linkPath := range targets {
		parentDir := filepath.Dir(linkPath)
		relTarget, err := filepath.Rel(parentDir, centralSkills)
		if err != nil {
			return statuses, err
		}

		info, lstatErr := os.Lstat(linkPath)
		if lstatErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				cur, readErr := os.Readlink(linkPath)
				if readErr == nil && filepath.Clean(filepath.Join(parentDir, cur)) == filepath.Clean(centralSkills) {
					statuses = append(statuses, LinkStatus{
						LinkPath: linkPath,
						Target:   cur,
						Status:   "OK",
						Message:  "already linked",
					})
					continue
				}
				hasConflict = true
				statuses = append(statuses, LinkStatus{
					LinkPath: linkPath,
					Target:   cur,
					Status:   "CONFLICT",
					Message:  fmt.Sprintf("existing symlink points to %q, expected %q", cur, relTarget),
				})
				continue
			}
			hasConflict = true
			statuses = append(statuses, LinkStatus{
				LinkPath: linkPath,
				Target:   relTarget,
				Status:   "CONFLICT",
				Message:  "real directory/file exists; migrate skills to dev-automation/skills and remove folder first",
			})
			continue
		}

		if dryRun {
			statuses = append(statuses, LinkStatus{
				LinkPath: linkPath,
				Target:   relTarget,
				Status:   "DRY_RUN",
				Message:  "would create symlink",
			})
			continue
		}
		toCreate = append(toCreate, plannedLink{linkPath: linkPath, parentDir: parentDir, relTarget: relTarget})
	}

	if hasConflict {
		return statuses, ErrLinkConflict
	}

	for _, pl := range toCreate {
		if err := os.MkdirAll(pl.parentDir, 0o755); err != nil {
			return statuses, err
		}
		if err := os.Symlink(pl.relTarget, pl.linkPath); err != nil {
			return statuses, err
		}
		statuses = append(statuses, LinkStatus{
			LinkPath: pl.linkPath,
			Target:   pl.relTarget,
			Status:   "LINKED",
			Message:  "symlink created (remember to git add for 120000 tracking)",
		})
	}

	return statuses, nil
}

// GitStatusPorcelain returns exact working-tree status including untracked files.
func GitStatusPorcelain(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain", "--untracked-files=all")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git status in %s: %w (%s)", dir, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// GitChangedPaths parses relative file paths from git status --porcelain output.
func GitChangedPaths(porcelain string) []string {
	var paths []string
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 4 {
			continue
		}
		p := strings.TrimSpace(line[3:])
		if idx := strings.Index(p, " -> "); idx >= 0 {
			p = strings.TrimSpace(p[idx+4:])
		}
		p = strings.Trim(p, `"`)
		if p != "" {
			paths = append(paths, filepath.ToSlash(p))
		}
	}
	return paths
}

// GitWorkingTreeFingerprint computes a content-sensitive fingerprint of the working tree
// combining porcelain status, SHA-256 of `git diff HEAD`, and SHA-256 hashes of all untracked files.
// Unlike porcelain status alone, this detects mutations to already-dirty tracked files and untracked files.
func GitWorkingTreeFingerprint(ctx context.Context, dir string) (string, error) {
	porcelain, err := GitStatusPorcelain(ctx, dir)
	if err != nil {
		return "", err
	}

	diffCmd := exec.CommandContext(ctx, "git", "diff", "HEAD")
	diffCmd.Dir = dir
	diffOut, err := diffCmd.Output()
	if err != nil {
		return "", fmt.Errorf("git diff in %s: %w", dir, err)
	}
	diffHash := sha256.Sum256(diffOut)

	untrackedCmd := exec.CommandContext(ctx, "git", "ls-files", "--others", "--exclude-standard")
	untrackedCmd.Dir = dir
	untrackedOut, err := untrackedCmd.Output()
	if err != nil {
		return "", fmt.Errorf("git ls-files untracked in %s: %w", dir, err)
	}
	var untrackedFiles []string
	for _, line := range strings.Split(string(untrackedOut), "\n") {
		if p := strings.TrimSpace(line); p != "" {
			untrackedFiles = append(untrackedFiles, p)
		}
	}
	sort.Strings(untrackedFiles)

	var b strings.Builder
	b.WriteString("porcelain:\n")
	b.WriteString(strings.TrimSpace(porcelain))
	b.WriteString("\ndiff_sha256:")
	b.WriteString(hex.EncodeToString(diffHash[:]))
	for _, rel := range untrackedFiles {
		data, rErr := os.ReadFile(filepath.Join(dir, rel))
		h := sha256.Sum256(data)
		b.WriteString("\nuntracked:")
		b.WriteString(filepath.ToSlash(rel))
		b.WriteString("=")
		if rErr != nil {
			b.WriteString("err:" + rErr.Error())
		} else {
			b.WriteString(hex.EncodeToString(h[:]))
		}
	}
	return b.String(), nil
}

// GitDiffSummary returns a bounded git diff (including newly created untracked files) for evaluation prompts.
func GitDiffSummary(ctx context.Context, dir string, maxBytes int) string {
	cmd := exec.CommandContext(ctx, "git", "diff", "--stat", "HEAD")
	cmd.Dir = dir
	statOut, _ := cmd.CombinedOutput()

	cmd2 := exec.CommandContext(ctx, "git", "diff", "HEAD")
	cmd2.Dir = dir
	diffOut, _ := cmd2.CombinedOutput()

	var b strings.Builder
	b.WriteString("=== git diff --stat ===\n")
	b.Write(statOut)
	b.WriteString("\n=== git diff ===\n")
	b.Write(diffOut)

	// Include newly created untracked files so Golden Set A/B reviewers can inspect them.
	untrackedCmd := exec.CommandContext(ctx, "git", "ls-files", "--others", "--exclude-standard")
	untrackedCmd.Dir = dir
	if untrackedOut, err := untrackedCmd.Output(); err == nil {
		var untracked []string
		for _, line := range strings.Split(string(untrackedOut), "\n") {
			if p := strings.TrimSpace(line); p != "" {
				untracked = append(untracked, p)
			}
		}
		sort.Strings(untracked)
		if len(untracked) > 0 {
			b.WriteString("\n=== untracked new files ===\n")
			for _, rel := range untracked {
				b.WriteString("\n--- new file: " + filepath.ToSlash(rel) + " ---\n")
				data, rErr := os.ReadFile(filepath.Join(dir, rel))
				if rErr != nil {
					b.WriteString(fmt.Sprintf("[unreadable: %v]\n", rErr))
					continue
				}
				const maxPerFile = 8000
				if len(data) > maxPerFile {
					b.Write(data[:maxPerFile])
					b.WriteString("\n... [file truncated]\n")
				} else {
					b.Write(data)
					if len(data) > 0 && data[len(data)-1] != '\n' {
						b.WriteByte('\n')
					}
				}
			}
		}
	}

	combined := b.String()
	if maxBytes > 0 && len(combined) > maxBytes {
		return combined[:maxBytes] + "\n... [diff truncated]"
	}
	return combined
}

func truncateTail(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "...[truncated]\n" + s[len(s)-max:]
}
