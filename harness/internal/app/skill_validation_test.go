package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSkillValidationCLIRequiresNoDaemonAndReportsActualFiles(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "example", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("---\nname: example\ndescription: Work\nmetadata:\n  status: official\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, logs bytes.Buffer
	args := []string{"validate-skills", "--skills-root", root}
	if code := RunCLI(t.Context(), args, nil, &out, &logs); code != 0 || !bytes.Contains(out.Bytes(), []byte("All skills passed validation.")) {
		t.Fatal(code, out.String(), logs.String())
	}
	if err := os.WriteFile(file, []byte("Missing header"), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := RunCLI(t.Context(), args, nil, &out, &logs); code != 1 || !bytes.Contains(out.Bytes(), []byte("frontmatter")) {
		t.Fatal(code, out.String(), logs.String())
	}
}
