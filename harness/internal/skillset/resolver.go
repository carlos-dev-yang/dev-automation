package skillset

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

const defaultMaxSkills = 8

// Resolver performs deterministic, non-RAG skill discovery, filtering, ranking, and composition.
type Resolver struct {
	repo *Repository
}

func NewResolver(repo *Repository) *Resolver {
	return &Resolver{repo: repo}
}

func (r *Resolver) Repository() *Repository {
	return r.repo
}

// Catalog returns all skills and discovered stacks/projects visible under the requested channel.
func (r *Resolver) Catalog(channel Channel) (Catalog, error) {
	ch, err := NormalizeChannel(string(channel))
	if err != nil {
		return Catalog{}, err
	}
	skills, warns, err := r.repo.Snapshot()
	if err != nil {
		return Catalog{}, err
	}

	stackSet := make(map[string]struct{})
	projectSet := make(map[string]struct{})
	summaries := make([]SkillSummary, 0, len(skills))

	for _, sk := range skills {
		if sk.Status == "deprecated" {
			continue
		}
		if ch == ChannelProd && sk.Status != "official" {
			continue
		}
		for _, sc := range sk.Scopes {
			if rest, ok := strings.CutPrefix(sc, "stack:"); ok && rest != "" {
				stackSet[rest] = struct{}{}
			}
			if rest, ok := strings.CutPrefix(sc, "project:"); ok && rest != "" {
				projectSet[rest] = struct{}{}
			}
		}
		summaries = append(summaries, SkillSummary{
			Name:           sk.Name,
			Description:    sk.Description,
			Status:         sk.Status,
			Version:        sk.Version,
			Stages:         sk.Stages,
			Scopes:         sk.Scopes,
			Roles:          sk.Roles,
			ReferenceCount: len(sk.References),
		})
	}

	return Catalog{
		Channel:           ch,
		TotalSkills:       len(summaries),
		Domains:           []Domain{DomainDesign, DomainDev, DomainVerify, DomainEvolve},
		AvailableStacks:   sortedKeys(stackSet),
		AvailableProjects: sortedKeys(projectSet),
		Skills:            summaries,
		Warnings:          warns,
	}, nil
}

// Deliver resolves and composes a prioritized skill bundle for the requested domain and context.
func (r *Resolver) Deliver(req DeliverRequest) (ComposedBundle, error) {
	domain, err := NormalizeDomain(string(req.Domain))
	if err != nil {
		return ComposedBundle{}, err
	}
	channel, err := NormalizeChannel(string(req.Channel))
	if err != nil {
		return ComposedBundle{}, err
	}
	detail, err := NormalizeDetailLevel(string(req.Detail))
	if err != nil {
		return ComposedBundle{}, err
	}

	maxSkills := req.MaxSkills
	if maxSkills <= 0 {
		maxSkills = defaultMaxSkills
	}

	skills, warns, err := r.repo.Snapshot()
	if err != nil {
		return ComposedBundle{}, err
	}

	normStacks := normalizeStacks(req.Stacks)
	normProject := strings.ToLower(strings.TrimSpace(req.Project))
	normService := strings.ToLower(strings.TrimSpace(req.ServiceType))
	normMode := strings.ToLower(strings.TrimSpace(req.Mode))
	queryTokens := expandQueryTokens(req.Query)

	var excluded ExcludedSummary
	type candidate struct {
		skill     Skill
		tier      string
		tierOrder int
		score     int
		reason    string
	}

	candidates := make([]candidate, 0, len(skills))
	for _, sk := range skills {
		if sk.Status == "deprecated" {
			excluded.Deprecated++
			continue
		}
		if channel == ChannelProd && sk.Status != "official" {
			excluded.DraftFiltered++
			continue
		}

		scopeMatch, tier, tierOrder, scopeReason := evaluateScopes(sk.Scopes, normStacks, normProject, normService)
		if !scopeMatch {
			excluded.ScopeMismatch++
			continue
		}

		stageMatch := matchesDomainStage(sk.Stages, domain, normMode)
		lexScore, matchedTerms := scoreLexical(sk, queryTokens)

		if tier == "general" {
			if len(queryTokens) == 0 || lexScore == 0 {
				excluded.ScopeMismatch++
				continue
			}
		} else if !stageMatch {
			excluded.StageMismatch++
			continue
		}

		score, reason := computeSelectionScore(sk, domain, normMode, tier, scopeReason, lexScore, matchedTerms)
		candidates = append(candidates, candidate{
			skill:     sk,
			tier:      tier,
			tierOrder: tierOrder,
			score:     score,
			reason:    reason,
		})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].tierOrder != candidates[j].tierOrder {
			return candidates[i].tierOrder < candidates[j].tierOrder
		}
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].skill.Name < candidates[j].skill.Name
	})

	if len(candidates) > maxSkills {
		candidates = candidates[:maxSkills]
	}

	applied := make([]AppliedSkill, 0, len(candidates))
	selectedSkills := make([]Skill, 0, len(candidates))
	refs := make([]ReferenceMeta, 0)
	for _, c := range candidates {
		applied = append(applied, AppliedSkill{
			Name:    c.skill.Name,
			Version: c.skill.Version,
			Status:  c.skill.Status,
			Tier:    c.tier,
			Reason:  c.reason,
			Score:   c.score,
		})
		selectedSkills = append(selectedSkills, c.skill)
		refs = append(refs, c.skill.References...)
	}

	now := time.Now().UTC()
	bundle := ComposedBundle{
		BundleID: newBundleID(now),
		Domain:   domain,
		Channel:  channel,
		ResolvedContext: ResolvedContext{
			Project:     normProject,
			ServiceType: normService,
			Stacks:      normStacks,
			Mode:        normMode,
			Detail:      string(detail),
		},
		SkillsApplied:       applied,
		ComposedMarkdown:    composeMarkdown(domain, channel, detail, applied, selectedSkills, refs),
		AvailableReferences: refs,
		ExcludedSummary:     excluded,
		Warnings:            warns,
		ResolvedAt:          now,
	}
	return bundle, nil
}

func normalizeStacks(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	aliases := map[string]string{
		"golang":       "go",
		"react-native": "rn",
		"reactnative":  "rn",
		"expo":         "rn",
		"postgresql":   "postgres",
		"pg":           "postgres",
		"sql":          "postgres",
		"typescript":   "ts",
		"javascript":   "js",
		"nextjs":       "web",
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			s := strings.ToLower(strings.TrimSpace(part))
			s = strings.TrimPrefix(s, "stack:")
			if s == "" {
				continue
			}
			if mapped, ok := aliases[s]; ok {
				s = mapped
			}
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func evaluateScopes(scopes []string, reqStacks []string, reqProject, reqService string) (bool, string, int, string) {
	if len(scopes) == 0 {
		return true, "general", 4, "unscoped"
	}

	var hasCore, hasGeneral bool
	var skillStacks, skillProjects, skillServices []string

	for _, sc := range scopes {
		switch {
		case sc == "core":
			hasCore = true
		case sc == "general":
			hasGeneral = true
		case strings.HasPrefix(sc, "stack:"):
			skillStacks = append(skillStacks, strings.TrimPrefix(sc, "stack:"))
		case strings.HasPrefix(sc, "project:"):
			skillProjects = append(skillProjects, strings.TrimPrefix(sc, "project:"))
		case strings.HasPrefix(sc, "service:"):
			skillServices = append(skillServices, strings.TrimPrefix(sc, "service:"))
		}
	}

	if len(skillServices) > 0 {
		if reqService == "" || !containsString(skillServices, reqService) {
			return false, "", 0, ""
		}
	}

	if len(skillProjects) > 0 {
		if reqProject == "" || !containsString(skillProjects, reqProject) {
			return false, "", 0, ""
		}
		return true, "project", 3, "project-match:" + reqProject
	}

	if len(skillStacks) > 0 {
		matched := intersectStrings(skillStacks, reqStacks)
		if len(matched) == 0 {
			return false, "", 0, ""
		}
		return true, "stack", 2, "stack-match:" + strings.Join(matched, "+")
	}

	if hasCore {
		return true, "core", 1, "core"
	}
	if hasGeneral {
		return true, "general", 4, "general"
	}
	return false, "", 0, ""
}

func matchesDomainStage(stages []string, domain Domain, mode string) bool {
	if len(stages) == 0 {
		return false
	}
	var allowed []string
	switch domain {
	case DomainDesign:
		allowed = []string{"stage-1"}
	case DomainDev:
		allowed = []string{"stage-2"}
	case DomainVerify:
		switch mode {
		case "golden-a", "release", "stage-3-a":
			allowed = []string{"stage-3-a"}
		case "golden-b", "review", "stage-3-b":
			allowed = []string{"stage-3-b"}
		default:
			allowed = []string{"stage-3-a", "stage-3-b"}
		}
	case DomainEvolve:
		allowed = []string{"stage-4"}
	}
	for _, st := range stages {
		if containsString(allowed, st) {
			return true
		}
	}
	return false
}

func computeSelectionScore(sk Skill, domain Domain, mode, tier, scopeReason string, lexScore int, matchedTerms []string) (int, string) {
	score := 100
	reasons := []string{scopeReason}

	if tier == "core" {
		score += 50
		if domain == DomainDesign && mode == "gate0" && sk.Name == "gate-blueprint-check" {
			score += 200
			reasons = append(reasons, "mode:gate0")
		}
		if domain == DomainDev && sk.Name == "impl-autonomous-slice" {
			score += 150
			reasons = append(reasons, "mandatory-core:stage-2")
		}
	}
	if sk.Status == "official" {
		score += 10
	}
	if lexScore > 0 {
		score += lexScore * 25
		if len(matchedTerms) > 3 {
			matchedTerms = matchedTerms[:3]
		}
		reasons = append(reasons, "query-match:"+strings.Join(matchedTerms, "+"))
	}
	return score, strings.Join(reasons, ",")
}

// synonymMap expands common Korean/English engineering terms to canonical lookup tokens
// without needing vector embeddings or external RAG infrastructure.
var synonymMap = map[string][]string{
	"db":     {"data", "model", "schema", "postgres", "supabase", "rls", "migration"},
	"데이터":    {"data", "model", "schema", "migration"},
	"데이터베이스": {"data", "model", "schema", "postgres", "rls"},
	"스키마":    {"data", "model", "schema", "postgres", "migration"},
	"마이그레이션": {"data", "model", "migration"},
	"권한":     {"rls", "auth", "security", "data"},
	"화면":     {"ui", "ux", "screen", "layout"},
	"디자인":    {"ui", "ux", "design"},
	"인터랙션":   {"ui", "ux", "flow"},
	"아키텍처":   {"system", "arch", "architecture", "boundary", "module"},
	"구조":     {"system", "arch", "architecture", "module"},
	"피처":     {"feature", "spec", "state"},
	"명세":     {"feature", "spec", "requirement"},
	"게이트":    {"gate", "blueprint", "check"},
	"청사진":    {"gate", "blueprint", "check"},
	"캐싱":     {"cache", "caching", "tanstack", "query", "fetch"},
	"조회":     {"query", "fetch", "tanstack"},
	"페칭":     {"fetch", "fetching", "tanstack", "query"},
	"리뷰":     {"review", "quality", "senior", "eval"},
	"테스트":    {"test", "release", "gate", "tdd", "vr"},
	"린트":     {"lint", "guardrails", "go", "static"},
	"가드레일":   {"guardrails", "lint", "hook", "go"},
	"글쓰기":    {"humanizer", "writing", "prose"},
}

func expandQueryTokens(query string) []string {
	raw := tokenize(query)
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw)*2)
	out := make([]string, 0, len(raw)*2)
	add := func(tok string) {
		if len([]rune(tok)) < 2 {
			return
		}
		if _, ok := seen[tok]; ok {
			return
		}
		seen[tok] = struct{}{}
		out = append(out, tok)
	}
	for _, t := range raw {
		add(t)
		for key, syns := range synonymMap {
			if t == key || strings.Contains(t, key) {
				for _, s := range syns {
					add(s)
				}
			}
		}
	}
	return out
}

func tokenize(text string) []string {
	var tokens []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			tokens = append(tokens, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			cur = append(cur, r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func scoreLexical(sk Skill, queryTokens []string) (int, []string) {
	if len(queryTokens) == 0 {
		return 0, nil
	}
	nameLower := strings.ToLower(sk.Name)
	descLower := strings.ToLower(sk.Description)
	headLower := strings.ToLower(strings.Join(sk.Headings, " "))

	score := 0
	var matched []string
	for _, tok := range queryTokens {
		hit := false
		if strings.Contains(nameLower, tok) {
			score += 3
			hit = true
		}
		if strings.Contains(descLower, tok) {
			score += 2
			hit = true
		}
		if strings.Contains(headLower, tok) {
			score++
			hit = true
		}
		if hit {
			matched = append(matched, tok)
		}
	}
	return score, matched
}

func composeMarkdown(domain Domain, channel Channel, detail DetailLevel, applied []AppliedSkill, skills []Skill, refs []ReferenceMeta) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Composed Skill Playbook (%s | channel=%s | detail=%s)\n\n", domain, channel, detail)
	b.WriteString("> Precedence Order: **1. Core Workflow & Guardrails** -> **2. Stack Standards** -> **3. Project Rules** -> **4. General**\n\n")

	if len(applied) == 0 {
		b.WriteString("_No matching skills found for the provided context._\n")
		return b.String()
	}

	b.WriteString("## Applied Skills\n")
	for _, a := range applied {
		fmt.Fprintf(&b, "- `%s` (v%s, status=%s, tier=%s, reason=%s)\n", a.Name, a.Version, a.Status, a.Tier, a.Reason)
	}
	b.WriteString("\n")

	for i, sk := range skills {
		a := applied[i]
		fmt.Fprintf(&b, "---\n\n## [%d] %s (`%s` v%s, %s)\n\n", i+1, sk.Name, a.Tier, sk.Version, sk.Status)
		if detail == DetailFull {
			b.WriteString(sk.Body)
		} else {
			b.WriteString(sk.CompactBody)
		}
		b.WriteString("\n\n")
	}

	if len(refs) > 0 {
		b.WriteString("---\n\n## Available On-Demand References (Progressive Disclosure)\n")
		b.WriteString("Use `rd_reference` (MCP) or `rd-harness ref --skill <name> --file <file>` (CLI) only when deep detail is needed:\n")
		for _, rf := range refs {
			fmt.Fprintf(&b, "- `%s` -> `%s` (%s)\n", rf.Skill, rf.File, rf.Title)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func newBundleID(now time.Time) string {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("bnd_%s", now.Format("20060102_150405"))
	}
	return fmt.Sprintf("bnd_%s_%s", now.Format("20060102_150405"), hex.EncodeToString(buf[:]))
}

func containsString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func intersectStrings(a, b []string) []string {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(b))
	for _, v := range b {
		set[v] = struct{}{}
	}
	var out []string
	for _, v := range a {
		if _, ok := set[v]; ok {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

func sortedKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
