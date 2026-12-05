package skillset

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

const (
	compactMaxLines = 55
	compactMaxRunes = 3000
)

// Repository loads and hot-reloads skills/*/SKILL.md directly from disk (D-02 SSoT).
// It keeps a thread-safe in-memory snapshot invalidated automatically whenever any file mtime/size changes.
type Repository struct {
	skillsDir string

	mu          sync.RWMutex
	fingerprint string
	skills      []Skill
	byName      map[string]Skill
	warnings    []string
}

// NewRepository creates a deterministic skill repository rooted at skillsDir.
func NewRepository(skillsDir string) *Repository {
	return &Repository{
		skillsDir: strings.TrimSpace(skillsDir),
		byName:    make(map[string]Skill),
	}
}

// SkillsDir returns the configured skills directory path.
func (r *Repository) SkillsDir() string {
	return r.skillsDir
}

// Snapshot returns the latest slice of parsed skills and any non-fatal load warnings.
func (r *Repository) Snapshot() ([]Skill, []string, error) {
	if err := r.ensureFresh(); err != nil {
		return nil, nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Skill, len(r.skills))
	copy(out, r.skills)
	warns := make([]string, len(r.warnings))
	copy(warns, r.warnings)
	return out, warns, nil
}

// Get returns a single skill by exact name.
func (r *Repository) Get(name string) (Skill, error) {
	if err := r.ensureFresh(); err != nil {
		return Skill{}, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	sk, ok := r.byName[strings.TrimSpace(name)]
	if !ok {
		return Skill{}, fmt.Errorf("%w: %q", ErrSkillNotFound, name)
	}
	return sk, nil
}

// ReadReference safely reads an on-demand reference file under skills/<skillName>/references/.
// It strictly blocks path traversal (../, absolute paths, symlink escapes).
func (r *Repository) ReadReference(skillName, relFile string) (string, error) {
	skillName = strings.TrimSpace(skillName)
	relFile = strings.TrimSpace(relFile)

	if skillName == "" || strings.ContainsAny(skillName, `/\`) || strings.Contains(skillName, "..") {
		return "", fmt.Errorf("%w: invalid skill name %q", ErrInvalidReferencePath, skillName)
	}
	if relFile == "" || filepath.IsAbs(relFile) {
		return "", fmt.Errorf("%w: path must be relative to skill dir", ErrInvalidReferencePath)
	}

	cleaned := filepath.ToSlash(filepath.Clean(relFile))
	if cleaned == "references" || !strings.HasPrefix(cleaned, "references/") || strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("%w: path must stay inside references/: %q", ErrInvalidReferencePath, relFile)
	}

	if _, err := r.Get(skillName); err != nil {
		return "", err
	}

	baseRefDir := filepath.Join(r.skillsDir, skillName, "references")
	absBase, err := filepath.Abs(baseRefDir)
	if err != nil {
		return "", fmt.Errorf("resolve references dir: %w", err)
	}
	realBase, err := filepath.EvalSymlinks(absBase)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: %s/%s", ErrReferenceNotFound, skillName, cleaned)
		}
		return "", fmt.Errorf("resolve references symlinks: %w", err)
	}

	target := filepath.Join(r.skillsDir, skillName, filepath.FromSlash(cleaned))
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("resolve target path: %w", err)
	}
	realTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: %s/%s", ErrReferenceNotFound, skillName, cleaned)
		}
		return "", fmt.Errorf("resolve target symlinks: %w", err)
	}

	relToBase, err := filepath.Rel(realBase, realTarget)
	if err != nil || relToBase == "." || strings.HasPrefix(relToBase, "..") || filepath.IsAbs(relToBase) {
		return "", fmt.Errorf("%w: target escapes references dir", ErrInvalidReferencePath)
	}

	info, err := os.Stat(realTarget)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrReferenceNotFound, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w: target is a directory", ErrInvalidReferencePath)
	}

	data, err := os.ReadFile(realTarget)
	if err != nil {
		return "", fmt.Errorf("read reference %s/%s: %w", skillName, cleaned, err)
	}
	return string(data), nil
}

func (r *Repository) ensureFresh() error {
	if r.skillsDir == "" {
		r.mu.Lock()
		r.fingerprint = ""
		r.skills = nil
		r.byName = make(map[string]Skill)
		r.warnings = nil
		r.mu.Unlock()
		return nil
	}

	fp, err := computeDirFingerprint(r.skillsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			r.mu.Lock()
			r.fingerprint = ""
			r.skills = nil
			r.byName = make(map[string]Skill)
			r.warnings = []string{fmt.Sprintf("skills directory not found: %s", r.skillsDir)}
			r.mu.Unlock()
			return nil
		}
		return fmt.Errorf("scan skills dir %s: %w", r.skillsDir, err)
	}

	r.mu.RLock()
	if r.fingerprint == fp && fp != "" {
		r.mu.RUnlock()
		return nil
	}
	r.mu.RUnlock()

	skills, warns, err := loadSkillsFromDir(r.skillsDir)
	if err != nil {
		return err
	}

	byName := make(map[string]Skill, len(skills))
	for _, sk := range skills {
		byName[sk.Name] = sk
	}

	r.mu.Lock()
	r.fingerprint = fp
	r.skills = skills
	r.byName = byName
	r.warnings = warns
	r.mu.Unlock()
	return nil
}

func computeDirFingerprint(skillsDir string) (string, error) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return "", err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	h := sha256.New()
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
			continue
		}
		skillFile := filepath.Join(skillsDir, e.Name(), "SKILL.md")
		if info, statErr := os.Stat(skillFile); statErr == nil {
			fmt.Fprintf(h, "%s|%d|%d\n", e.Name(), info.ModTime().UnixNano(), info.Size())
		}
		refDir := filepath.Join(skillsDir, e.Name(), "references")
		if refInfo, statErr := os.Stat(refDir); statErr == nil && refInfo.IsDir() {
			_ = filepath.WalkDir(refDir, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() {
					return nil
				}
				if fi, err := d.Info(); err == nil {
					rel, _ := filepath.Rel(skillsDir, path)
					fmt.Fprintf(h, "ref:%s|%d|%d\n", filepath.ToSlash(rel), fi.ModTime().UnixNano(), fi.Size())
				}
				return nil
			})
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type rawFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Metadata    struct {
		Status  string   `yaml:"status"`
		Version string   `yaml:"version"`
		Stages  []string `yaml:"stages"`
		Scopes  []string `yaml:"scopes"`
		Roles   []string `yaml:"roles"`
	} `yaml:"metadata"`
}

func loadSkillsFromDir(skillsDir string) ([]Skill, []string, error) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("read skills dir %s: %w", skillsDir, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var skills []Skill
	var warnings []string

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
			continue
		}
		skillFile := filepath.Join(skillsDir, e.Name(), "SKILL.md")
		data, err := os.ReadFile(skillFile)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				warnings = append(warnings, fmt.Sprintf("skipped %s: read error: %v", e.Name(), err))
			}
			continue
		}
		sk, warn := parseSkillFile(e.Name(), skillFile, string(data))
		if warn != "" {
			warnings = append(warnings, warn)
			continue
		}
		sk.References = scanReferences(e.Name(), filepath.Join(skillsDir, e.Name()))
		skills = append(skills, sk)
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	return skills, warnings, nil
}

func parseSkillFile(dirName, filePath, content string) (Skill, string) {
	rawFM, body, ok := splitFrontmatter(content)
	if !ok {
		return Skill{}, fmt.Sprintf("skipped %s: missing YAML frontmatter", dirName)
	}

	var fm rawFrontmatter
	if err := yaml.Unmarshal([]byte(rawFM), &fm); err != nil {
		return Skill{}, fmt.Sprintf("skipped %s: invalid YAML frontmatter: %v", dirName, err)
	}

	name := strings.TrimSpace(fm.Name)
	if name == "" {
		name = dirName
	}
	status := strings.ToLower(strings.TrimSpace(fm.Metadata.Status))
	if status == "" {
		status = "draft"
	}
	version := strings.TrimSpace(fm.Metadata.Version)
	if version == "" {
		version = "0.0"
	}

	trimmedBody := strings.TrimSpace(body)
	sk := Skill{
		Name:        name,
		Description: strings.TrimSpace(fm.Description),
		Status:      status,
		Version:     version,
		Stages:      normalizeSlice(fm.Metadata.Stages),
		Scopes:      normalizeSlice(fm.Metadata.Scopes),
		Roles:       normalizeSlice(fm.Metadata.Roles),
		Headings:    extractHeadings(trimmedBody),
		Body:        trimmedBody,
		CompactBody: extractCompactBody(trimmedBody),
		FilePath:    filePath,
	}
	return sk, ""
}

func splitFrontmatter(content string) (string, string, bool) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return "", "", false
	}
	rest := normalized[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	if idx >= 0 {
		return rest[:idx], rest[idx+len("\n---\n"):], true
	}
	if strings.HasSuffix(rest, "\n---") {
		return rest[:len(rest)-len("\n---")], "", true
	}
	return "", "", false
}

func normalizeSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, v := range in {
		n := strings.ToLower(strings.TrimSpace(v))
		if n == "" {
			continue
		}
		if _, dup := seen[n]; dup {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out
}

func extractHeadings(body string) []string {
	var headings []string
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "## ") || strings.HasPrefix(t, "### ") {
			h := strings.TrimSpace(strings.TrimLeft(t, "#"))
			if h != "" {
				headings = append(headings, h)
			}
		}
	}
	return headings
}

func extractCompactBody(body string) string {
	lines := strings.Split(body, "\n")
	truncated := false
	if len(lines) > compactMaxLines {
		lines = lines[:compactMaxLines]
		truncated = true
	}
	joined := strings.TrimSpace(strings.Join(lines, "\n"))
	runes := []rune(joined)
	if len(runes) > compactMaxRunes {
		joined = strings.TrimSpace(string(runes[:compactMaxRunes]))
		truncated = true
	}
	if truncated {
		joined += "\n\n_(truncated in compact mode; request detail=full for complete SKILL.md)_"
	}
	return joined
}

func scanReferences(skillName, skillDir string) []ReferenceMeta {
	refDir := filepath.Join(skillDir, "references")
	info, err := os.Stat(refDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	var refs []ReferenceMeta
	_ = filepath.WalkDir(refDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, err := filepath.Rel(skillDir, path)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		title := readReferenceTitle(path, d.Name())
		refs = append(refs, ReferenceMeta{
			Skill: skillName,
			File:  relSlash,
			Title: title,
		})
		return nil
	})
	sort.Slice(refs, func(i, j int) bool { return refs[i].File < refs[j].File })
	return refs
}

func readReferenceTitle(path, fallback string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || t == "---" {
			continue
		}
		if strings.HasPrefix(t, "#") {
			title := strings.TrimSpace(strings.TrimLeft(t, "#"))
			if title != "" {
				return title
			}
		}
		return truncateRunes(t, 80)
	}
	return fallback
}

func truncateRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "..."
}
