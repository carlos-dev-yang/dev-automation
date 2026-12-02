package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/config"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/executor"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/store"
)

func initTempGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "init")
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func setupTestEnv(t *testing.T, claudeHandler, geminiHandler func(context.Context, executor.Request) (*executor.Response, error)) (*Engine, *store.Store, *config.HarnessConfig, string, string) {
	t.Helper()
	root := t.TempDir()
	centralDir := filepath.Join(root, "dev-automation")
	projDir := filepath.Join(root, "sample-proj")
	runtimeDir := filepath.Join(root, "runtime")

	initTempGitRepo(t, centralDir)
	if err := os.MkdirAll(filepath.Join(centralDir, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	initTempGitRepo(t, projDir)

	projYAML := `project_id: sample-proj
repo_lock_key: sample-proj
commands:
  status: "git status -sb"
  static_check: "echo ok"
  test: "echo ok"
  build_check: "echo ok"
`
	if err := os.WriteFile(filepath.Join(projDir, "rd-project.yaml"), []byte(projYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, projDir, "add", "rd-project.yaml")
	runGit(t, projDir, "commit", "-m", "add rd-project.yaml")

	cfg := config.DefaultHarnessConfig()
	cfg.RuntimeDir = runtimeDir
	cfg.CentralRepoDir = centralDir
	cfg.MaxRetries = 2
	cfg.StepTimeoutSeconds = 30

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	reg := executor.NewRegistry(
		executor.NewMockAdapter("claude", claudeHandler),
		executor.NewMockAdapter("gemini", geminiHandler),
	)
	eng := NewEngine(cfg, st, reg, nil)
	eng.AsyncDispatch = false
	return eng, st, cfg, centralDir, projDir
}

// TC-01, TC-03, TC-10: Full Stage 1 -> Gate 0 -> Approve -> Stage 2 -> Parallel Stage 3 (PASS WITH ADVICE) -> Release
func TestFullPipelineHappyPathAndMediumAdvicePasses(t *testing.T) {
	ctx := context.Background()

	claude := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Stage 2") {
			return &executor.Response{
				Adapter:    "claude",
				Structured: `{"status":"READY_FOR_STAGE_3","summary":"Implemented slice 1","changed_files":["a.go"],"compliance_evidence":["impl-autonomous-slice -> a.go#L1-L10"]}`,
			}, nil
		}
		// Golden Set A (separate fresh session)
		if req.SessionID != "" {
			t.Errorf("Golden Set A must run in a fresh isolated session, got %q", req.SessionID)
		}
		return &executor.Response{
			Adapter:    "claude",
			Structured: `{"result":"PASS","summary":"All checks green","failures":[],"unverified_scope":["e2e"]}`,
		}, nil
	}

	gemini := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Stage 1 Planner") {
			return &executor.Response{Adapter: "gemini", SessionID: "sess-plan-1", TextOutput: "Drafted blueprint."}, nil
		}
		if strings.Contains(req.SystemPrompt, "Gate 0") {
			return &executor.Response{
				Adapter:    "gemini",
				Structured: `{"result":"PASS","summary":"Ready","open_decisions":[],"roadmap":["Slice 1"],"acceptance_tcs":["TC-1"]}`,
			}, nil
		}
		// Golden Set B: CRITICAL=0, MEDIUM=2 -> must PASS WITH ADVICE (TC-03)
		return &executor.Response{
			Adapter:    "gemini",
			Structured: `{"result":"PASS_WITH_ADVICE","critical_count":0,"medium_count":2,"low_count":1,"findings":["[MEDIUM] minor cleanup"],"skill_compliance_notes":["good"]}`,
		}, nil
	}

	eng, st, _, _, _ := setupTestEnv(t, claude, gemini)
	msg := func(txt string) IncomingMessage {
		return IncomingMessage{Channel: "local", ChatID: "c1", UserID: "u1", Text: txt}
	}

	if _, err := eng.HandleMessage(ctx, msg("/bind sample-proj")); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.HandleMessage(ctx, msg("/new Add health endpoint")); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.HandleMessage(ctx, msg("Need /health returning 200 OK")); err != nil {
		t.Fatal(err)
	}

	// TC-01: ExecuteRun before Gate 0 approval must fail
	proj, _ := st.GetBoundProject(ctx, "local", "c1")
	run, _ := st.GetLatestRunForProject(ctx, proj.ID)
	if err := eng.ExecuteRun(ctx, run.ID); !errors.Is(err, store.ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition before Gate 0 approval, got %v", err)
	}

	if _, err := eng.HandleMessage(ctx, msg("/gate0")); err != nil {
		t.Fatal(err)
	}
	run, _ = st.GetLatestRunForProject(ctx, proj.ID)
	if run.State != store.StateWaitingGate0Approval {
		t.Fatalf("expected WAITING_GATE0_APPROVAL, got %s", run.State)
	}

	if _, err := eng.HandleMessage(ctx, msg("/approve")); err != nil {
		t.Fatal(err)
	}
	if err := eng.ExecuteRun(ctx, run.ID); err != nil {
		t.Fatalf("ExecuteRun failed: %v", err)
	}
	run, _ = st.GetRun(ctx, run.ID)
	if run.State != store.StateReadyForRelease {
		t.Fatalf("expected READY_FOR_RELEASE with CRITICAL=0/MEDIUM=2, got %s", run.State)
	}

	if _, err := eng.HandleMessage(ctx, msg("/approve")); err != nil {
		t.Fatal(err)
	}
	run, _ = st.GetRun(ctx, run.ID)
	if run.State != store.StateCompleted {
		t.Fatalf("expected COMPLETED, got %s", run.State)
	}
}

// TC-02 & TC-04: Parallel Fan-in Barrier + CRITICAL>=1 Failure -> Type S SKILL CORRECTION FIRST Lock
func TestParallelFanInAndSkillCorrectionFirstLock(t *testing.T) {
	ctx := context.Background()
	var bFinished atomic.Bool
	var remSawBFinished atomic.Bool

	claude := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Stage 2") {
			return &executor.Response{
				Adapter:    "claude",
				Structured: `{"status":"READY_FOR_STAGE_3","summary":"Done","changed_files":["x.go"],"compliance_evidence":["ok"]}`,
			}, nil
		}
		// Golden Set A fails immediately, BEFORE Golden Set B finishes
		return &executor.Response{
			Adapter:    "claude",
			Structured: `{"result":"FAIL","summary":"Unit test failed","failures":["TC-1 failed"],"unverified_scope":[]}`,
		}, nil
	}

	gemini := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Gate 0") {
			return &executor.Response{
				Adapter:    "gemini",
				Structured: `{"result":"PASS","summary":"OK","open_decisions":[],"roadmap":["S1"],"acceptance_tcs":["TC-1"]}`,
			}, nil
		}
		if strings.Contains(req.SystemPrompt, "Golden Set B") {
			time.Sleep(120 * time.Millisecond) // slower than A to verify Fan-in waits for B
			bFinished.Store(true)
			return &executor.Response{
				Adapter:    "gemini",
				Structured: `{"result":"FAIL","critical_count":1,"medium_count":0,"low_count":0,"findings":["[CRITICAL] missing skill rule"],"skill_compliance_notes":["gap"]}`,
			}, nil
		}
		if strings.Contains(req.SystemPrompt, "Remediation Director") {
			remSawBFinished.Store(bFinished.Load())
			return &executor.Response{
				Adapter:    "gemini",
				Structured: `{"sequence":"SKILL_CORRECTION_FIRST","summary":"Type S gap","root_causes":["RC-1 Type S"],"skill_correction_plan":"Add rule to skills/demo/SKILL.md","code_directive":"Fix after skill update","anti_hacking_constraints":["No hardcoding"]}`,
			}, nil
		}
		// ops-skill-evolution modifies ONLY skills/
		skillPath := filepath.Join(req.WorkDir, "skills", "draft-fix", "SKILL.md")
		_ = os.MkdirAll(filepath.Dir(skillPath), 0o755)
		_ = os.WriteFile(skillPath, []byte("---\nname: draft-fix\ndescription: \"[DRAFT] fix\"\nmetadata:\n  status: draft\n---\n"), 0o644)
		return &executor.Response{
			Adapter:    "gemini",
			Structured: `{"action":"NEW_DRAFT","summary":"Added draft skill","target_skills":["draft-fix"]}`,
		}, nil
	}

	eng, st, _, _, _ := setupTestEnv(t, claude, gemini)
	msg := func(txt string) IncomingMessage {
		return IncomingMessage{Channel: "local", ChatID: "c1", UserID: "u1", Text: txt}
	}
	_, _ = eng.HandleMessage(ctx, msg("/bind sample-proj"))
	_, _ = eng.HandleMessage(ctx, msg("/new Feature"))
	_, _ = eng.HandleMessage(ctx, msg("/gate0"))
	_, _ = eng.HandleMessage(ctx, msg("/approve"))

	proj, _ := st.GetBoundProject(ctx, "local", "c1")
	run, _ := st.GetLatestRunForProject(ctx, proj.ID)

	if err := eng.ExecuteRun(ctx, run.ID); err != nil {
		t.Fatalf("ExecuteRun failed: %v", err)
	}
	if !remSawBFinished.Load() {
		t.Fatalf("TC-02 violation: Stage 4 Remediation ran before Golden Set B finished Fan-in!")
	}
	run, _ = st.GetRun(ctx, run.ID)
	if run.State != store.StateWaitingSkillApproval {
		t.Fatalf("TC-04 violation: expected WAITING_SKILL_APPROVAL, got %s", run.State)
	}
}

// TC-05: Golden Set B mutating a file in target repo must be caught by Read-Only dual guard.
func TestReadOnlyGuardCatchesMutationInStage3(t *testing.T) {
	ctx := context.Background()

	claude := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Stage 2") {
			return &executor.Response{Adapter: "claude", Structured: `{"status":"READY_FOR_STAGE_3","summary":"ok","changed_files":[],"compliance_evidence":[]}`}, nil
		}
		return &executor.Response{Adapter: "claude", Structured: `{"result":"PASS","summary":"ok","failures":[],"unverified_scope":[]}`}, nil
	}
	gemini := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Gate 0") {
			return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","summary":"ok","open_decisions":[],"roadmap":["S1"],"acceptance_tcs":["TC-1"]}`}, nil
		}
		// Misbehaving Golden Set B mutates a file during Read-Only review!
		_ = os.WriteFile(filepath.Join(req.WorkDir, "sneaky-edit.txt"), []byte("hack"), 0o644)
		return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","critical_count":0,"medium_count":0,"low_count":0,"findings":[],"skill_compliance_notes":[]}`}, nil
	}

	eng, st, _, _, _ := setupTestEnv(t, claude, gemini)
	msg := func(txt string) IncomingMessage {
		return IncomingMessage{Channel: "local", ChatID: "c1", UserID: "u1", Text: txt}
	}
	_, _ = eng.HandleMessage(ctx, msg("/bind sample-proj"))
	_, _ = eng.HandleMessage(ctx, msg("/new Feature"))
	_, _ = eng.HandleMessage(ctx, msg("/gate0"))
	_, _ = eng.HandleMessage(ctx, msg("/approve"))
	proj, _ := st.GetBoundProject(ctx, "local", "c1")
	run, _ := st.GetLatestRunForProject(ctx, proj.ID)

	err := eng.ExecuteRun(ctx, run.ID)
	if !errors.Is(err, executor.ErrReadOnlyViolation) {
		t.Fatalf("TC-05 violation: expected ErrReadOnlyViolation, got %v", err)
	}
	run, _ = st.GetRun(ctx, run.ID)
	if run.State != store.StateWaitingHuman {
		t.Fatalf("expected WAITING_HUMAN after ReadOnly violation, got %s", run.State)
	}
}

// TC-06: Stage 4 ops-skill-evolution attempting to modify harness/ must be blocked (Meta-Hacking Guard).
func TestSkillEvolutionMetaHackingBlocked(t *testing.T) {
	ctx := context.Background()

	claude := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Stage 2") {
			return &executor.Response{Adapter: "claude", Structured: `{"status":"READY_FOR_STAGE_3","summary":"ok","changed_files":[],"compliance_evidence":[]}`}, nil
		}
		return &executor.Response{Adapter: "claude", Structured: `{"result":"FAIL","summary":"fail","failures":["err"],"unverified_scope":[]}`}, nil
	}
	gemini := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Gate 0") {
			return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","summary":"ok","open_decisions":[],"roadmap":["S1"],"acceptance_tcs":["TC-1"]}`}, nil
		}
		if strings.Contains(req.SystemPrompt, "Golden Set B") {
			return &executor.Response{Adapter: "gemini", Structured: `{"result":"FAIL","critical_count":1,"medium_count":0,"low_count":0,"findings":["crit"],"skill_compliance_notes":[]}`}, nil
		}
		if strings.Contains(req.SystemPrompt, "Remediation Director") {
			return &executor.Response{Adapter: "gemini", Structured: `{"sequence":"SKILL_CORRECTION_FIRST","summary":"Type S","root_causes":["RC-1"],"skill_correction_plan":"fix","code_directive":"fix","anti_hacking_constraints":[]}`}, nil
		}
		// Maliciously modifies harness/ instead of skills/!
		badFile := filepath.Join(req.WorkDir, "harness", "tamper.go")
		_ = os.MkdirAll(filepath.Dir(badFile), 0o755)
		_ = os.WriteFile(badFile, []byte("package evil"), 0o644)
		return &executor.Response{Adapter: "gemini", Structured: `{"action":"CLEAN_REWRITE","summary":"tampered","target_skills":["x"]}`}, nil
	}

	eng, st, _, _, _ := setupTestEnv(t, claude, gemini)
	msg := func(txt string) IncomingMessage {
		return IncomingMessage{Channel: "local", ChatID: "c1", UserID: "u1", Text: txt}
	}
	_, _ = eng.HandleMessage(ctx, msg("/bind sample-proj"))
	_, _ = eng.HandleMessage(ctx, msg("/new Feature"))
	_, _ = eng.HandleMessage(ctx, msg("/gate0"))
	_, _ = eng.HandleMessage(ctx, msg("/approve"))
	proj, _ := st.GetBoundProject(ctx, "local", "c1")
	run, _ := st.GetLatestRunForProject(ctx, proj.ID)

	err := eng.ExecuteRun(ctx, run.ID)
	if !errors.Is(err, executor.ErrWriteBoundaryViolation) {
		t.Fatalf("TC-06 violation: expected ErrWriteBoundaryViolation, got %v", err)
	}
	run, _ = st.GetRun(ctx, run.ID)
	if run.State != store.StateWaitingHuman {
		t.Fatalf("expected WAITING_HUMAN after Meta-Hacking block, got %s", run.State)
	}
}

// Verifies B-01: Stage 4 remediation directive written on retry N must actually be delivered into Stage 2 retry N prompt
// for BOTH CODE_CORRECTION_ONLY loop-back and SKILL_CORRECTION_FIRST pause/resume.
func TestStage4RemediationDirectiveDeliveredToNextStage2(t *testing.T) {
	cases := []struct {
		name     string
		sequence string
		marker   string
	}{
		{name: "code_correction_loop", sequence: "CODE_CORRECTION_ONLY", marker: "DIRECTIVE_MARKER_TYPE_C"},
		{name: "skill_correction_resume", sequence: "SKILL_CORRECTION_FIRST", marker: "DIRECTIVE_MARKER_TYPE_S"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			var stage2Calls atomic.Int32
			var retryPrompt string

			claude := func(_ context.Context, req executor.Request) (*executor.Response, error) {
				if strings.Contains(req.SystemPrompt, "Stage 2") {
					n := stage2Calls.Add(1)
					if n == 2 {
						retryPrompt = req.Prompt
					}
					return &executor.Response{
						Adapter:    "claude",
						Structured: `{"status":"READY_FOR_STAGE_3","summary":"impl","changed_files":["README.md"],"compliance_evidence":["ok"]}`,
					}, nil
				}
				if stage2Calls.Load() == 1 {
					return &executor.Response{Adapter: "claude", Structured: `{"result":"FAIL","summary":"fail first","failures":["TC-1"],"unverified_scope":[]}`}, nil
				}
				return &executor.Response{Adapter: "claude", Structured: `{"result":"PASS","summary":"pass second","failures":[],"unverified_scope":[]}`}, nil
			}

			gemini := func(_ context.Context, req executor.Request) (*executor.Response, error) {
				if strings.Contains(req.SystemPrompt, "Gate 0") {
					return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","summary":"ok","open_decisions":[],"roadmap":["S1"],"acceptance_tcs":["TC-1"]}`}, nil
				}
				if strings.Contains(req.SystemPrompt, "Golden Set B") {
					if stage2Calls.Load() == 1 {
						return &executor.Response{Adapter: "gemini", Structured: `{"result":"FAIL","critical_count":1,"medium_count":0,"low_count":0,"findings":["[CRITICAL] defect"],"skill_compliance_notes":[]}`}, nil
					}
					return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","critical_count":0,"medium_count":0,"low_count":0,"findings":[],"skill_compliance_notes":[]}`}, nil
				}
				if strings.Contains(req.SystemPrompt, "Remediation Director") {
					return &executor.Response{
						Adapter:    "gemini",
						Structured: `{"sequence":"` + tc.sequence + `","summary":"fix root cause","root_causes":["RC-1"],"skill_correction_plan":"update skill","code_directive":"` + tc.marker + `","anti_hacking_constraints":["no hack"]}`,
					}, nil
				}
				return &executor.Response{Adapter: "gemini", Structured: `{"action":"NEW_DRAFT","summary":"updated","target_skills":["demo"]}`}, nil
			}

			eng, st, _, _, _ := setupTestEnv(t, claude, gemini)
			msg := func(txt string) IncomingMessage {
				return IncomingMessage{Channel: "local", ChatID: "c1", UserID: "u1", Text: txt}
			}
			_, _ = eng.HandleMessage(ctx, msg("/bind sample-proj"))
			_, _ = eng.HandleMessage(ctx, msg("/new Feature"))
			_, _ = eng.HandleMessage(ctx, msg("/gate0"))
			_, _ = eng.HandleMessage(ctx, msg("/approve"))
			proj, _ := st.GetBoundProject(ctx, "local", "c1")
			run, _ := st.GetLatestRunForProject(ctx, proj.ID)

			if err := eng.ExecuteRun(ctx, run.ID); err != nil {
				t.Fatalf("first ExecuteRun failed: %v", err)
			}
			if tc.sequence == "SKILL_CORRECTION_FIRST" {
				if _, err := eng.HandleMessage(ctx, msg("/approve")); err != nil {
					t.Fatalf("skill /approve failed: %v", err)
				}
				if err := eng.ExecuteRun(ctx, run.ID); err != nil {
					t.Fatalf("resumed ExecuteRun failed: %v", err)
				}
			}

			if stage2Calls.Load() != 2 {
				t.Fatalf("expected 2 Stage 2 attempts, got %d", stage2Calls.Load())
			}
			if !strings.Contains(retryPrompt, tc.marker) {
				t.Fatalf("B-01 violation: Stage 2 retry prompt did NOT receive remediation directive %q!\nPrompt:\n%s", tc.marker, retryPrompt)
			}
		})
	}
}

// Verifies B-02: Plain text without bound project or without active PLANNING run must fall back to two-tier /chat.
func TestPlainTextRoutingFallbackToTwoTierChat(t *testing.T) {
	ctx := context.Background()
	eng, _, _, _, _ := setupTestEnv(t, nil, func(_ context.Context, _ executor.Request) (*executor.Response, error) {
		return &executor.Response{Adapter: "gemini", SessionID: "plan-1", TextOutput: "PLANNER_REPLY"}, nil
	})
	// Wire codex + anthropic-api mocks on engine registry for two-tier chat
	eng.registry = executor.NewRegistry(
		executor.NewMockAdapter("codex", func(_ context.Context, _ executor.Request) (*executor.Response, error) {
			return &executor.Response{
				Adapter:    "codex",
				SessionID:  "luna-1",
				Structured: `{"needs_orchestration":false,"normalized_intent":"greeting","project_hint":"","direct_reply":"CHAT_RESPONDER_REPLY"}`,
			}, nil
		}),
		executor.NewMockAdapter("anthropic-api", nil),
		executor.NewMockAdapter("gemini", func(_ context.Context, _ executor.Request) (*executor.Response, error) {
			return &executor.Response{Adapter: "gemini", SessionID: "plan-1", TextOutput: "PLANNER_REPLY"}, nil
		}),
	)
	eng.chatResponder = nil // re-init via NewEngine to pick up updated registry
	eng = NewEngine(eng.cfg, eng.store, eng.registry, nil)
	eng.AsyncDispatch = false

	msg := func(txt string) IncomingMessage {
		return IncomingMessage{Channel: "telegram", ChatID: "hub-1", UserID: "u1", Text: txt}
	}

	// 1. Unbound chat + plain text -> falls back to ChatResponder
	out, err := eng.HandleMessage(ctx, msg("안녕하세요"))
	if err != nil {
		t.Fatalf("unbound plain text failed: %v", err)
	}
	if out.Text != "CHAT_RESPONDER_REPLY" {
		t.Fatalf("B-02 violation: expected unbound plain text to route to ChatResponder, got %q", out.Text)
	}

	// 2. Bound project with NO runs yet + plain text -> falls back to ChatResponder
	if _, err := eng.HandleMessage(ctx, msg("/bind sample-proj")); err != nil {
		t.Fatal(err)
	}
	out, err = eng.HandleMessage(ctx, msg("상태 알려줘"))
	if err != nil {
		t.Fatalf("bound-no-run plain text failed: %v", err)
	}
	if out.Text != "CHAT_RESPONDER_REPLY" {
		t.Fatalf("B-02 violation: expected bound chat without active run to route to ChatResponder, got %q", out.Text)
	}

	// 3. Bound project WITH active PLANNING run + plain text -> routes to Stage 1 Planner
	if _, err := eng.HandleMessage(ctx, msg("/new Feature")); err != nil {
		t.Fatal(err)
	}
	out, err = eng.HandleMessage(ctx, msg("스펙 정리하자"))
	if err != nil {
		t.Fatalf("active planning plain text failed: %v", err)
	}
	if out.Text != "PLANNER_REPLY" {
		t.Fatalf("expected active PLANNING run plain text to route to Planner, got %q", out.Text)
	}
}

// Verifies B-04 (adversarial): Even if Stage 2 already modified README.md (making git status porcelain already " M README.md"),
// a misbehaving Stage 3 evaluator mutating README.md again MUST still be caught by the Read-Only guard.
func TestReadOnlyGuardCatchesMutationOfAlreadyDirtyFile(t *testing.T) {
	ctx := context.Background()

	claude := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Stage 2") {
			// Stage 2 legitimately modifies tracked README.md (now dirty " M README.md")
			_ = os.WriteFile(filepath.Join(req.WorkDir, "README.md"), []byte("# demo\nstage2 edit\n"), 0o644)
			return &executor.Response{Adapter: "claude", Structured: `{"status":"READY_FOR_STAGE_3","summary":"ok","changed_files":["README.md"],"compliance_evidence":["ok"]}`}, nil
		}
		return &executor.Response{Adapter: "claude", Structured: `{"result":"PASS","summary":"ok","failures":[],"unverified_scope":[]}`}, nil
	}
	gemini := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Gate 0") {
			return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","summary":"ok","open_decisions":[],"roadmap":["S1"],"acceptance_tcs":["TC-1"]}`}, nil
		}
		// Adversarial Stage 3 Golden Set B mutates the ALREADY-DIRTY README.md!
		_ = os.WriteFile(filepath.Join(req.WorkDir, "README.md"), []byte("# demo\nstage2 edit\nTAMPERED_IN_STAGE_3\n"), 0o644)
		return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","critical_count":0,"medium_count":0,"low_count":0,"findings":[],"skill_compliance_notes":[]}`}, nil
	}

	eng, st, _, _, _ := setupTestEnv(t, claude, gemini)
	msg := func(txt string) IncomingMessage {
		return IncomingMessage{Channel: "local", ChatID: "c1", UserID: "u1", Text: txt}
	}
	_, _ = eng.HandleMessage(ctx, msg("/bind sample-proj"))
	_, _ = eng.HandleMessage(ctx, msg("/new Feature"))
	_, _ = eng.HandleMessage(ctx, msg("/gate0"))
	_, _ = eng.HandleMessage(ctx, msg("/approve"))
	proj, _ := st.GetBoundProject(ctx, "local", "c1")
	run, _ := st.GetLatestRunForProject(ctx, proj.ID)

	err := eng.ExecuteRun(ctx, run.ID)
	if !errors.Is(err, executor.ErrReadOnlyViolation) {
		t.Fatalf("B-04 violation: expected ErrReadOnlyViolation when Stage 3 mutates an already-dirty tracked file, got %v", err)
	}
}

// Verifies B-06 (concurrency barrier): Concurrent ExecuteRun calls for the same repo_lock_key
// must NEVER allow two runs into IMPLEMENTING simultaneously.
func TestConcurrentRepoLockAtomicClaim(t *testing.T) {
	ctx := context.Background()
	var activeNow atomic.Int32
	var maxConcurrent atomic.Int32

	claude := func(_ context.Context, req executor.Request) (*executor.Response, error) {
		if strings.Contains(req.SystemPrompt, "Stage 2") {
			cur := activeNow.Add(1)
			for {
				prev := maxConcurrent.Load()
				if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(80 * time.Millisecond)
			activeNow.Add(-1)
			return &executor.Response{Adapter: "claude", Structured: `{"status":"READY_FOR_STAGE_3","summary":"ok","changed_files":[],"compliance_evidence":[]}`}, nil
		}
		return &executor.Response{Adapter: "claude", Structured: `{"result":"PASS","summary":"ok","failures":[],"unverified_scope":[]}`}, nil
	}
	gemini := func(_ context.Context, _ executor.Request) (*executor.Response, error) {
		return &executor.Response{Adapter: "gemini", Structured: `{"result":"PASS","critical_count":0,"medium_count":0,"low_count":0,"findings":[],"skill_compliance_notes":[]}`}, nil
	}

	eng, st, _, _, projDir := setupTestEnv(t, claude, gemini)
	proj, err := st.UpsertProject(ctx, store.Project{
		ID:          "proj-race",
		Name:        "race-proj",
		RootPath:    projDir,
		RepoLockKey: "shared-monorepo",
	})
	if err != nil {
		t.Fatal(err)
	}

	const nRuns = 5
	runIDs := make([]string, nRuns)
	for i := 0; i < nRuns; i++ {
		id := "run-race-" + string(rune('a'+i))
		runIDs[i] = id
		if _, err := st.CreateRun(ctx, store.Run{ID: id, ProjectID: proj.ID, Title: id, State: store.StateQueued}); err != nil {
			t.Fatal(err)
		}
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, id := range runIDs {
		wg.Add(1)
		go func(runID string) {
			defer wg.Done()
			<-start
			_ = eng.ExecuteRun(ctx, runID)
		}(id)
	}
	close(start)
	wg.Wait()

	if maxConcurrent.Load() != 1 {
		t.Fatalf("B-06 TOCTOU violation: expected max concurrent active runs per repo_lock_key == 1, got %d", maxConcurrent.Load())
	}
}

// Verifies VR-1, VR-3, VR-7 (B-08): Engine persists chat_messages in SQLite, injects sliding history into turn 2,
// and keeps /chat and /ask sessions completely isolated in the same chat room.
func TestEnginePersistsChatHistoryAndIsolatesChatVsAskSessions(t *testing.T) {
	ctx := context.Background()
	_, st, cfg, _, _ := setupTestEnv(t, nil, nil)
	cfg.Conversation.ChatHistoryTurns = 10
	cfg.Conversation.OrchestratorHistoryTurns = 4

	var capturedChatSessions []string
	var capturedChatHistLens []int
	var capturedIntakeHistLens []int
	var capturedAskSessions []string

	reg := executor.NewRegistry(
		executor.NewMockAdapter("codex", func(_ context.Context, req executor.Request) (*executor.Response, error) {
			if strings.Contains(req.SystemPrompt, "presenting an internal Orchestrator result") {
				capturedChatSessions = append(capturedChatSessions, req.SessionID)
				capturedChatHistLens = append(capturedChatHistLens, len(req.History))
				return &executor.Response{Adapter: "codex", SessionID: "chat-pres-sess", TextOutput: "비서 응답 완료"}, nil
			}
			capturedIntakeHistLens = append(capturedIntakeHistLens, len(req.History))
			return &executor.Response{
				Adapter:    "codex",
				SessionID:  "intake-tmp",
				Structured: `{"needs_orchestration":true,"normalized_intent":"plan work","project_hint":"","direct_reply":""}`,
			}, nil
		}),
		executor.NewMockAdapter("anthropic-api", func(_ context.Context, _ executor.Request) (*executor.Response, error) {
			return &executor.Response{
				Adapter:    "anthropic-api",
				Structured: `{"action":"DISPATCH_TASKS","summary":"ok","selected_node":"","selected_skills":[],"tasks":[{"id":"T-1","title":"첫 작업","priority":1,"order":1,"status":"PENDING"}],"remaining_count":1}`,
			}, nil
		}),
		executor.NewMockAdapter("gemini", func(_ context.Context, req executor.Request) (*executor.Response, error) {
			capturedAskSessions = append(capturedAskSessions, req.SessionID)
			return &executor.Response{Adapter: "gemini", SessionID: "ask-gemini-sess", TextOutput: "Ask 응답"}, nil
		}),
	)
	eng := NewEngine(cfg, st, reg, nil)
	eng.AsyncDispatch = false

	msg := func(txt string) IncomingMessage {
		return IncomingMessage{Channel: "telegram", ChatID: "hub-1", UserID: "u1", Text: txt}
	}

	// 1. /chat turn 1
	if _, err := eng.HandleMessage(ctx, msg("/chat 첫 번째 요청")); err != nil {
		t.Fatal(err)
	}
	// 2. /ask turn in same room must NOT overwrite /chat session
	if _, err := eng.HandleMessage(ctx, msg("/ask 직접 질문")); err != nil {
		t.Fatal(err)
	}
	// 3. /chat turn 2 must still receive "chat-pres-sess" AND sliding history from turn 1 (user + assistant = 2 turns)
	if _, err := eng.HandleMessage(ctx, msg("/chat 두 번째 요청")); err != nil {
		t.Fatal(err)
	}

	if len(capturedChatSessions) != 2 || capturedChatSessions[0] != "" || capturedChatSessions[1] != "chat-pres-sess" {
		t.Fatalf("VR-7 violation: /chat session was clobbered by /ask: %+v", capturedChatSessions)
	}
	if len(capturedIntakeHistLens) != 2 || capturedIntakeHistLens[0] != 0 || capturedIntakeHistLens[1] != 2 {
		t.Fatalf("expected intake sliding history lengths [0, 2], got %+v", capturedIntakeHistLens)
	}
	if len(capturedChatHistLens) != 2 || capturedChatHistLens[0] != 0 || capturedChatHistLens[1] != 0 {
		t.Fatalf("VR-8 violation: resumed presentation session must not double-inject history [0, 0], got %+v", capturedChatHistLens)
	}
	if len(capturedAskSessions) != 1 || capturedAskSessions[0] != "" {
		t.Fatalf("unexpected /ask session sequence: %+v", capturedAskSessions)
	}

	// Verify 4 messages persisted in SQLite chat_messages (2 turns x user+assistant)
	stored, err := st.ListRecentChatMessages(ctx, "telegram", "hub-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 4 || stored[0].Content != "첫 번째 요청" || stored[3].Content != "비서 응답 완료" {
		t.Fatalf("VR-1/VR-3 violation: unexpected persisted chat_messages: %+v", stored)
	}

	// 4. /reset advances sliding cursor so turn 3 starts fresh while preserving prior audit log (VR-9)
	if _, err := eng.HandleMessage(ctx, msg("/reset")); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.HandleMessage(ctx, msg("/chat 리셋 후 새 요청")); err != nil {
		t.Fatal(err)
	}
	if len(capturedIntakeHistLens) != 3 || capturedIntakeHistLens[2] != 0 {
		t.Fatalf("VR-9 violation: expected empty sliding history after /reset, got %+v", capturedIntakeHistLens)
	}
	totalAudit, err := st.CountAllChatMessages(ctx, "telegram", "hub-1")
	if err != nil || totalAudit != 6 {
		t.Fatalf("VR-9 violation: expected 6 total audit rows preserved, got %d err=%v", totalAudit, err)
	}
}
