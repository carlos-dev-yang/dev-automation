package localexec

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Chat struct {
	usagePath  string
	runner     *process.CommandRunner
	executable string
	env        []string
}

func NewChat(r *process.CommandRunner, exe string, env []string, usagePath string) *Chat {
	c := &Chat{usagePath: usagePath, runner: r, executable: exe}
	for _, e := range env {
		key, _, _ := strings.Cut(e, "=")
		switch key {
		case "HOME", "PATH", "TMPDIR", "CODEX_HOME":
			c.env = append(c.env, e)
		}
	}
	return c
}

const chatSchema = `{"type":"object","additionalProperties":false,"required":["action","message","reason","tier","review","design","risk","size"],"properties":{"action":{"enum":["answer","question","read","work","external"],"type":"string"},"message":{"type":"string"},"reason":{"type":"string"},"tier":{"type":"string"},"review":{"type":"string"},"design":{"type":"string"},"risk":{"type":"string","enum":["low","high"]},"size":{"type":"string","enum":["single","multiple"]}}}`

func (c *Chat) Decide(ctx context.Context, id string, p domain.Profile, input []byte) (domain.ChatDecision, domain.ExecutionUsage, error) {
	return c.DecideObserved(ctx, id, p, input, nil)
}
func (c *Chat) DecideObserved(ctx context.Context, id string, p domain.Profile, input []byte, observe func(string, domain.ExecutionUsage)) (domain.ChatDecision, domain.ExecutionUsage, error) {
	var d domain.ChatDecision
	var usage domain.ExecutionUsage
	dir, err := os.MkdirTemp("", "rd-chat-")
	if err != nil {
		return d, usage, err
	}
	defer os.RemoveAll(dir)
	if err = os.WriteFile(filepath.Join(dir, "schema.json"), []byte(chatSchema), 0600); err != nil {
		return d, usage, err
	}
	args := []string{"exec", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check", "--sandbox", "read-only", "--disable", "shell_tool", "--disable", "apps", "--disable", "plugins", "-c", `web_search="disabled"`, "-m", p.Model, "-c", `model_reasoning_effort="` + p.Effort + `"`, "--json", "--output-schema", "schema.json", "-o", "response.json", "-"}
	out, err := c.runner.Run(ctx, process.Spec{ObserveStdout: observeFrames(observe), OperationKey: "chat:" + id, Executable: c.executable, Args: args, CWD: dir, Env: c.env, Stdin: input, MaxOutputBytes: 1 << 20, Timeout: 50 * time.Second})
	usage = observeUsage(out)
	recordUsage(c.usagePath, "chat:"+id, domain.RolePolicy{Role: "host", Model: p.Model, Effort: p.Effort}, input, out, usage)
	if err != nil || !out.ExitKnown || out.ExitCode != 0 || out.TimedOut || out.Truncated {
		return d, usage, domain.ErrEvidenceUnavailable
	}
	raw, err := os.ReadFile(filepath.Join(dir, "response.json"))
	if err != nil {
		return d, usage, err
	}
	err = domain.DecodeStrict(raw, &d)
	return d, usage, err
}
