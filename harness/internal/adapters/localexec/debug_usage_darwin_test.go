package localexec

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestChatUsageCopy(t *testing.T) {
	dir := t.TempDir()
	m, err := process.Open(filepath.Join(dir, "processes"))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	exe := filepath.Join(dir, "provider")
	const frame = `{"type":"turn.completed", "usage":{"input_tokens":10,"cached_input_tokens":8,"output_tokens":2}}`
	script := "#!/bin/sh\n/bin/cat >/dev/null\necho secret >&2\necho '{\"type\":\"item.completed\",\"text\":\"secret\"}'\necho '" + frame + "'\necho '{}' >response.json\n"
	if err = os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "debug-probe")
	c := NewChat(process.NewCommandRunner(m), exe, []string{"PATH=/usr/bin:/bin"}, path)
	input := []byte("원문\r\n<test>\n")
	_, u, err := c.Decide(t.Context(), "probe", domain.Profile{Model: "test", Effort: "low"}, input)
	if err != nil || u.InputTokens.Value != 10 {
		t.Fatal(err, u)
	}
	key := "chat:probe"
	recordUsage(path, key, domain.RolePolicy{}, nil, process.Output{}, domain.ExecutionUsage{})
	file := filepath.Join(path, operationID(key)+".json")
	raw, err := os.ReadFile(file)
	var d usageCopy
	if err != nil || json.Unmarshal(raw, &d) != nil || d.Input != string(input) || d.Hash != domain.Digest(input) || d.Call != key || len(d.Frames) != 1 || d.Frames[0] != frame+"\n" || d.Tokens.Cached == nil || *d.Tokens.Cached != 8 || bytes.Contains(raw, []byte("secret")) {
		t.Fatal("missing or incorrect debug copy", err)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unsafe file")
	}
}

func TestUsageFolderProtection(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if publishUsage(link, "data", usageCopy{}) == nil {
		t.Fatal("followed link")
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if publishUsage(dir, "data", usageCopy{}) == nil {
		t.Fatal("public folder")
	}
}
