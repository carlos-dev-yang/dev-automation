package skillvalidate_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillvalidate"
)

func TestCatalogValidationChecksAuthoringWithoutRuntimeAdmission(t *testing.T) {
	root := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("example/SKILL.md", "---\nname: example\ndescription: >-\n  [DRAFT] Minimal authoring fixture\nmetadata:\n  status: draft\n---\n[Local](references/rule.md#section) [Web](https://example.com)\n")
	put("example/references/rule.md", "# Rule\n")
	report, err := skillvalidate.Validate(root)
	if err != nil || len(report.Errors) != 0 || len(report.Warnings) != 0 || len(report.Skills) != 1 {
		t.Fatal(report, err)
	}
	if err := os.Remove(filepath.Join(root, "example/references/rule.md")); err != nil {
		t.Fatal(err)
	}
	put("wrong-name/SKILL.md", "---\nname: another\ndescription: Work\nmetadata:\n  status: invalid\n---\nBody\n")
	put("missing-header/SKILL.md", "No header\n")
	put("unexpected.txt", "No manual index\n")
	report, err = skillvalidate.Validate(root)
	if err != nil || len(report.Errors) != 5 {
		t.Fatal(report, err)
	}
	all := strings.Join(report.Errors, "\n")
	for _, part := range []string{"broken relative link", "does not match", "invalid metadata.status", "frontmatter", "non-directory"} {
		if !strings.Contains(all, part) {
			t.Fatal(part, report)
		}
	}
}

func TestCatalogWarningsRemainNonBlockingAndMalformedYAMLIsRejected(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "example")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "SKILL.md")
	text := "---\nname: example\ndescription: Work\nmetadata:\n  status: draft\n---\n" + strings.Repeat("line\n", 151)
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := skillvalidate.Validate(root)
	if err != nil || len(r.Errors) != 0 || len(r.Warnings) != 2 {
		t.Fatal(r, err)
	}
	if err := os.WriteFile(file, []byte("---\nname: example\nname: duplicate\ndescription: Work\n---\nBody"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err = skillvalidate.Validate(root)
	if err != nil || len(r.Errors) != 1 {
		t.Fatal(r, err)
	}
	if _, err = skillvalidate.Validate(filepath.Join(root, "absent")); err == nil {
		t.Fatal("missing catalog succeeded")
	}
}
