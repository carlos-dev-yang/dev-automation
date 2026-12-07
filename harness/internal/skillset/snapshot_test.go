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

func TestBundleRestoresOnlyItsFrozenSelectedReferences(t *testing.T) {
	ctx := context.Background()
	store, err := evidencefs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	catalog, err := skillset.Load(ctx, skillset.FromFS(fstest.MapFS{"base/SKILL.md": {Data: skill("base", "official", "core", "fixed instructions")}, "base/assets/template.md": {Data: []byte("template")}, "other/SKILL.md": {Data: skill("other", "official", "core", "not selected")}, "other/assets/private.md": {Data: []byte("not in this bundle")}}))
	if err != nil {
		t.Fatal(err)
	}
	source, err := catalog.SaveSnapshot(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err = skillset.LoadSnapshot(ctx, store, source)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := catalog.Select(skillset.Query{Channel: "prod", RequiredIDs: []string{"base"}, ContextBudgetBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := skillset.SaveBundle(ctx, store, source, selected)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := skillset.LoadBundle(ctx, store, saved)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != selected.ID || restored.Must != selected.Must {
		t.Fatal("bundle changed on restart")
	}
	if _, err := restored.ReadReference("other", "assets/private.md"); err == nil {
		t.Fatal("unselected source content exposed")
	}
	asset, err := restored.ReadReference("base", "assets/template.md")
	if err != nil || string(asset) != "template" {
		t.Fatalf("reference unavailable: %q %v", asset, err)
	}
}
