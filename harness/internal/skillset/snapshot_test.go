package skillset_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

func TestApprovedSnapshotSurvivesCheckoutChangeAndMissingEvidenceBlocksReload(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := evidencefs.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := fstest.MapFS{"base/SKILL.md": {Data: skill("base", "official", "core", "fixed policy")}, "base/assets/template.md": {Data: []byte("fixed asset")}}
	catalog, err := skillset.Load(ctx, skillset.FromFS(source))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := catalog.SaveSnapshot(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	source["base/SKILL.md"].Data = skill("base", "official", "core", "new policy")
	source["base/assets/template.md"].Data = []byte("new asset")
	loaded, err := skillset.LoadSnapshot(ctx, store, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := loaded.Select(skillset.Query{Channel: "prod", RequiredIDs: []string{"base"}, ContextBudgetBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if bundle.SourceSnapshotID != snapshot.ID {
		t.Fatal("bundle detached from approved source")
	}
	data, err := bundle.ReadReference("base", "assets/template.md")
	if err != nil || string(data) != "fixed asset" {
		t.Fatalf("checkout substituted snapshot: %q %v", data, err)
	}
	again, err := loaded.SaveSnapshot(ctx, store)
	if err != nil || again != snapshot {
		t.Fatal("snapshot roundtrip unstable")
	}
	manifestBytes, err := store.Read(ctx, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var manifest domain.SkillSnapshot
	if err := domain.DecodeStrict(manifestBytes, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "objects", manifest.Files[0].Content.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := skillset.LoadSnapshot(ctx, store, snapshot); err == nil {
		t.Fatal("missing approved source silently replaced")
	}
}
