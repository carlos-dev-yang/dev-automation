package skillset

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func realRepoSkillsDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "skills")
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("expected repo skills dir at %s: %v", dir, err)
	}
	return dir
}

// VR-01: dev domain with [rn, supabase] includes core + RN + Supabase skills and excludes Go/other-project skills.
func TestDeliver_VR01_DevStackIsolation(t *testing.T) {
	res := NewResolver(NewRepository(realRepoSkillsDir(t)))
	bundle, err := res.Deliver(DeliverRequest{
		Domain:  DomainDev,
		Channel: ChannelDev,
		Stacks:  []string{"react-native", "supabase"},
		Detail:  DetailCompact,
	})
	if err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}

	names := appliedNames(bundle)
	mustContain(t, names, "impl-autonomous-slice")
	mustContain(t, names, "rn-foundation-standard")
	mustContain(t, names, "tanstack-query-data-fetching")
	mustContain(t, names, "supabase")

	mustNotContain(t, names, "setup-go-guardrails")
	mustNotContain(t, names, "beta-feedback-triage")
	mustNotContain(t, names, "eval-release-pr-gate")

	if bundle.BundleID == "" {
		t.Fatal("expected non-empty bundle_id")
	}
	if !strings.Contains(bundle.ComposedMarkdown, "impl-autonomous-slice") {
		t.Fatal("expected composed markdown to include core skill")
	}
}

// VR-02: design domain with DB/RLS Korean query ranks design-data-model highest among design skills.
func TestDeliver_VR02_DesignLexicalRanking(t *testing.T) {
	res := NewResolver(NewRepository(realRepoSkillsDir(t)))
	bundle, err := res.Deliver(DeliverRequest{
		Domain:  DomainDesign,
		Channel: ChannelDev,
		Query:   "DB 스키마와 RLS 마이그레이션 설계",
	})
	if err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}
	if len(bundle.SkillsApplied) == 0 {
		t.Fatal("expected at least one applied skill")
	}
	if bundle.SkillsApplied[0].Name != "design-data-model" {
		t.Fatalf("expected design-data-model ranked first, got %q (all=%v)", bundle.SkillsApplied[0].Name, appliedNames(bundle))
	}
	if !strings.Contains(bundle.SkillsApplied[0].Reason, "query-match:") {
		t.Fatalf("expected query-match reason, got %q", bundle.SkillsApplied[0].Reason)
	}
}

// VR-03: Progressive disclosure separates references from default bundle and serves them on demand.
func TestReadReference_VR03_ProgressiveDisclosure(t *testing.T) {
	repo := NewRepository(realRepoSkillsDir(t))
	res := NewResolver(repo)

	bundle, err := res.Deliver(DeliverRequest{
		Domain:  DomainDesign,
		Channel: ChannelDev,
		Mode:    "gate0",
	})
	if err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}
	if len(bundle.AvailableReferences) == 0 {
		t.Fatal("expected gate-blueprint-check to expose available_references")
	}

	ref := bundle.AvailableReferences[0]
	content, err := repo.ReadReference(ref.Skill, ref.File)
	if err != nil {
		t.Fatalf("ReadReference(%s, %s) failed: %v", ref.Skill, ref.File, err)
	}
	if strings.TrimSpace(content) == "" {
		t.Fatal("expected non-empty reference content")
	}
}

// VR-04: prod channel filters draft skills; project-scoped skills never leak to other projects.
func TestDeliver_VR04_ChannelAndProjectIsolation(t *testing.T) {
	res := NewResolver(NewRepository(realRepoSkillsDir(t)))

	prodBundle, err := res.Deliver(DeliverRequest{
		Domain:  DomainDev,
		Channel: ChannelProd,
		Stacks:  []string{"rn", "supabase", "go"},
	})
	if err != nil {
		t.Fatalf("Deliver prod failed: %v", err)
	}
	for _, a := range prodBundle.SkillsApplied {
		if a.Status != "official" {
			t.Fatalf("prod channel leaked non-official skill: %s (%s)", a.Name, a.Status)
		}
	}
	if prodBundle.ExcludedSummary.DraftFiltered == 0 {
		t.Fatal("expected draft skills to be counted in DraftFiltered under prod channel")
	}

	// Project-scoped skill beta-feedback-triage (project:app-factory, stage-4) must not leak to another project.
	otherProj, err := res.Deliver(DeliverRequest{
		Domain:  DomainEvolve,
		Channel: ChannelDev,
		Project: "other-project",
	})
	if err != nil {
		t.Fatalf("Deliver evolve other-project failed: %v", err)
	}
	mustNotContain(t, appliedNames(otherProj), "beta-feedback-triage")

	matchProj, err := res.Deliver(DeliverRequest{
		Domain:  DomainEvolve,
		Channel: ChannelDev,
		Project: "app-factory",
	})
	if err != nil {
		t.Fatalf("Deliver evolve app-factory failed: %v", err)
	}
	mustContain(t, appliedNames(matchProj), "beta-feedback-triage")
}

// VR-05: Path traversal attempts in ReadReference are strictly blocked.
func TestReadReference_VR05_PathTraversalBlocked(t *testing.T) {
	repo := NewRepository(realRepoSkillsDir(t))
	cases := []struct {
		skill string
		file  string
	}{
		{"supabase", "../../AGENTS.md"},
		{"supabase", "references/../../AGENTS.md"},
		{"supabase", "/etc/passwd"},
		{"supabase", "SKILL.md"},
		{"../skills", "references/foo.md"},
		{"supabase", "references"},
	}
	for _, tc := range cases {
		_, err := repo.ReadReference(tc.skill, tc.file)
		if !errors.Is(err, ErrInvalidReferencePath) {
			t.Fatalf("expected ErrInvalidReferencePath for (%q, %q), got %v", tc.skill, tc.file, err)
		}
	}
}

// VR-06: Broken YAML frontmatter, empty skills dir, and invalid domain never panic.
func TestDeliver_VR06_BoundaryAndMalformedInput(t *testing.T) {
	tmp := t.TempDir()
	brokenDir := filepath.Join(tmp, "broken-skill")
	if err := os.MkdirAll(brokenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenDir, "SKILL.md"), []byte("---\nname: [unclosed\n---\nbody"), 0o644); err != nil {
		t.Fatal(err)
	}
	goodDir := filepath.Join(tmp, "good-core")
	if err := os.MkdirAll(goodDir, 0o755); err != nil {
		t.Fatal(err)
	}
	goodMD := "---\nname: good-core\ndescription: Good core skill\nmetadata:\n  status: official\n  version: \"1.0\"\n  stages: [stage-2]\n  scopes: [core]\n---\n## Rule\nFollow rule."
	if err := os.WriteFile(filepath.Join(goodDir, "SKILL.md"), []byte(goodMD), 0o644); err != nil {
		t.Fatal(err)
	}

	res := NewResolver(NewRepository(tmp))
	bundle, err := res.Deliver(DeliverRequest{Domain: DomainDev, Channel: ChannelDev})
	if err != nil {
		t.Fatalf("unexpected error with broken skill present: %v", err)
	}
	if len(bundle.Warnings) == 0 {
		t.Fatal("expected warning for malformed skill")
	}
	mustContain(t, appliedNames(bundle), "good-core")

	if _, err := res.Deliver(DeliverRequest{Domain: Domain("unknown")}); !errors.Is(err, ErrInvalidDomain) {
		t.Fatalf("expected ErrInvalidDomain, got %v", err)
	}
	if _, err := res.Deliver(DeliverRequest{Domain: DomainDev, Channel: Channel("staging")}); !errors.Is(err, ErrInvalidChannel) {
		t.Fatalf("expected ErrInvalidChannel, got %v", err)
	}

	emptyRes := NewResolver(NewRepository(filepath.Join(tmp, "does-not-exist")))
	emptyBundle, err := emptyRes.Deliver(DeliverRequest{Domain: DomainDev})
	if err != nil {
		t.Fatalf("expected graceful empty bundle for missing skills dir, got %v", err)
	}
	if len(emptyBundle.SkillsApplied) != 0 {
		t.Fatalf("expected 0 skills for missing dir, got %d", len(emptyBundle.SkillsApplied))
	}
}

// VR-07: Concurrent Deliver calls while SKILL.md is hot-reloaded on disk have zero data races and pick up new versions.
func TestDeliver_VR07_ConcurrentHotReload(t *testing.T) {
	tmp := t.TempDir()
	skillDir := filepath.Join(tmp, "live-core")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(skillDir, "SKILL.md")
	writeVer := func(ver string) {
		body := "---\nname: live-core\ndescription: Live skill\nmetadata:\n  status: official\n  version: \"" + ver + "\"\n  stages: [stage-2]\n  scopes: [core]\n---\n## Version " + ver + "\nBody text."
		if err := os.WriteFile(skillPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		// Ensure filesystem mtime granularity advances reliably across APFS/ext4.
		future := time.Now().Add(2 * time.Second)
		_ = os.Chtimes(skillPath, future, future)
	}

	writeVer("1.0")
	res := NewResolver(NewRepository(tmp))

	b1, err := res.Deliver(DeliverRequest{Domain: DomainDev})
	if err != nil || len(b1.SkillsApplied) != 1 || b1.SkillsApplied[0].Version != "1.0" {
		t.Fatalf("expected initial v1.0, got err=%v applied=%+v", err, b1.SkillsApplied)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if _, err := res.Deliver(DeliverRequest{Domain: DomainDev}); err != nil {
					t.Errorf("concurrent Deliver error: %v", err)
				}
			}
		}()
	}

	writeVer("2.0")
	wg.Wait()

	b2, err := res.Deliver(DeliverRequest{Domain: DomainDev})
	if err != nil || len(b2.SkillsApplied) != 1 || b2.SkillsApplied[0].Version != "2.0" {
		t.Fatalf("expected hot-reloaded v2.0, got err=%v applied=%+v", err, b2.SkillsApplied)
	}
}

func TestCatalog_DevVsProd(t *testing.T) {
	res := NewResolver(NewRepository(realRepoSkillsDir(t)))
	devCat, err := res.Catalog(ChannelDev)
	if err != nil {
		t.Fatalf("Catalog(dev) failed: %v", err)
	}
	prodCat, err := res.Catalog(ChannelProd)
	if err != nil {
		t.Fatalf("Catalog(prod) failed: %v", err)
	}
	if devCat.TotalSkills <= prodCat.TotalSkills {
		t.Fatalf("expected dev catalog (%d) > prod catalog (%d)", devCat.TotalSkills, prodCat.TotalSkills)
	}
	if len(devCat.AvailableStacks) == 0 {
		t.Fatal("expected discovered stacks in dev catalog")
	}
}

func appliedNames(b ComposedBundle) []string {
	out := make([]string, 0, len(b.SkillsApplied))
	for _, a := range b.SkillsApplied {
		out = append(out, a.Name)
	}
	return out
}

func mustContain(t *testing.T, list []string, want string) {
	t.Helper()
	for _, v := range list {
		if v == want {
			return
		}
	}
	t.Fatalf("expected %q in %v", want, list)
}

func mustNotContain(t *testing.T, list []string, unwanted string) {
	t.Helper()
	for _, v := range list {
		if v == unwanted {
			t.Fatalf("did not expect %q in %v", unwanted, list)
		}
	}
}
