package skillset_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

func skill(name, status, scope, body string) []byte {
	return []byte("---\nname: " + name + "\ndescription: test\nmetadata:\n  status: " + status + "\n  version: '1.0'\n  scopes: [" + scope + "]\n  roles: [implementer]\n---\n" + body)
}
func TestSelectionKeepsRequiredContentAndImmutableReferences(t *testing.T) {
	source := fstest.MapFS{
		"base/SKILL.md":            {Data: skill("base", "official", "core", "필수 규칙 전체")},
		"base/references/guide.md": {Data: []byte("frozen guide")},
		"go-only/SKILL.md":         {Data: skill("go-only", "draft", "stack:go", "Go rule")},
		"other/SKILL.md":           {Data: skill("other", "official", "project:other", "not this project")},
	}
	catalog, err := skillset.Load(context.Background(), skillset.FromFS(source))
	if err != nil {
		t.Fatal(err)
	}
	query := skillset.Query{AutoSelect: true, Role: "implementer", Channel: "prod", Project: "p", Stack: "go", RequiredIDs: []string{"base"}, ContextBudgetBytes: 4096}
	bundle, err := catalog.Select(query)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Skills) != 1 || bundle.Skills[0].Name != "base" || !strings.Contains(bundle.Must, "필수 규칙 전체") {
		t.Fatalf("hard filter or content loss: %+v", bundle)
	}
	query.Role = "reviewer"
	query.RequiredIDs = []string{"base", "base"}
	cross, e := catalog.Select(query)
	if e != nil || len(cross.Skills) != 1 || cross.ID != bundle.ID {
		t.Fatal("explicit cross-role use", e)
	}
	query.RequiredIDs = nil
	auto, e := catalog.Select(query)
	if e != nil || len(auto.Skills) != 0 {
		t.Fatal("unrelated automatic injection", e)
	}
	query.RequiredIDs = []string{"base"}
	again, err := catalog.Select(query)
	if err != nil || again.ID != bundle.ID {
		t.Fatal("unstable selection")
	}
	source["base/references/guide.md"].Data = []byte("changed checkout")
	data, err := bundle.ReadReference("base", "references/guide.md")
	if err != nil || string(data) != "frozen guide" {
		t.Fatalf("reference drift: %q %v", data, err)
	}
	query.RequiredIDs = []string{"go-only"}
	if _, err := catalog.Select(query); err == nil {
		t.Fatal("prod required draft bypassed")
	}
	query.Channel = "dev"
	if _, err := catalog.Select(query); err != nil {
		t.Fatal(err)
	}
	query.ContextBudgetBytes = 1
	if _, err := catalog.Select(query); !errors.Is(err, skillset.ErrBundleBudget) {
		t.Fatalf("required text silently truncated: %v", err)
	}
}
func TestLocalSourceRejectsEscapingReference(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private.md")
	if err := os.WriteFile(outside, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "base", "references"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "base", "SKILL.md"), skill("base", "official", "core", "body"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "base", "references", "escape.md")); err != nil {
		t.Fatal(err)
	}
	source, err := skillset.OpenLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if _, err := skillset.Load(context.Background(), source); err == nil {
		t.Fatal("symlink escape included in snapshot")
	}
}
func FuzzFrontmatterNeverPanics(f *testing.F) {
	f.Add(skill("base", "official", "core", "body"))
	f.Add([]byte("---\nname: x\nname: y\n---\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := skillset.Parse("base", data)
		if err == nil && (parsed.Name != "base" || parsed.Body == "") {
			t.Fatal("accepted incomplete skill")
		}
	})
}
func TestDuplicateOrAmbiguousFrontmatterIsRejected(t *testing.T) {
	raw := strings.Replace(string(skill("base", "official", "core", "body")), "name: base", "name: base\nname: different", 1)
	if _, err := skillset.Parse("base", []byte(raw)); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatalf("duplicate metadata: %v", err)
	}
}

func TestRepositoryCatalogCanBeLoadedThroughConfinedSource(t *testing.T) {
	root, err := filepath.Abs("../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	source, err := skillset.OpenLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	catalog, err := skillset.Load(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := catalog.Select(skillset.Query{Role: "implementer", Channel: "dev", RequiredIDs: []string{"impl-design-driven"}, ContextBudgetBytes: 16384})
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Skills) != 1 || bundle.Skills[0].Name != "impl-design-driven" {
		t.Fatal("explicit workflow selection imported unrelated skills")
	}
}

func TestReviewReferencedAssetIsFrozenAndChangesBundleIdentity(t *testing.T) {
	source := fstest.MapFS{
		"base/SKILL.md":            {Data: skill("base", "official", "core", "See references/guide.md")},
		"base/references/guide.md": {Data: []byte("Use [template](../assets/template.md)")},
		"base/assets/template.md":  {Data: []byte("original template")},
	}
	query := skillset.Query{Role: "implementer", Channel: "prod", RequiredIDs: []string{"base"}, ContextBudgetBytes: 4096}
	catalog, err := skillset.Load(context.Background(), skillset.FromFS(source))
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := catalog.Select(query)
	if err != nil {
		t.Fatal(err)
	}
	data, err := bundle.ReadReference("base", "assets/template.md")
	if err != nil || string(data) != "original template" {
		t.Fatalf("lost local dependency: %q %v", data, err)
	}
	source["base/assets/template.md"].Data = []byte("changed template")
	next, err := skillset.Load(context.Background(), skillset.FromFS(source))
	if err != nil {
		t.Fatal(err)
	}
	changed, err := next.Select(query)
	if err != nil {
		t.Fatal(err)
	}
	if changed.ID == bundle.ID {
		t.Fatal("asset change did not alter bundle identity")
	}
	data, err = bundle.ReadReference("base", "assets/template.md")
	if err != nil || string(data) != "original template" {
		t.Fatal("frozen dependency mutated")
	}
}
