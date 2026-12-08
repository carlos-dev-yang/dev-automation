// Package skillvalidate checks repository authoring rules without granting
// runtime skill admission, trust, or publication authority.
package skillvalidate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Skill struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Lines  int    `json:"lines"`
}
type Report struct {
	Skills   []Skill  `json:"skills"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var linkPattern = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)

func Validate(root string) (Report, error) {
	r := Report{Skills: []Skill{}, Errors: []string{}, Warnings: []string{}}
	entries, err := os.ReadDir(root)
	if err != nil {
		return r, err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if !e.IsDir() && e.Type()&os.ModeSymlink == 0 {
			r.Errors = append(r.Errors, "Unexpected non-directory in skills/: "+e.Name())
			continue
		}
		r.check(filepath.Join(root, e.Name(), "SKILL.md"), e.Name())
	}
	return r, nil
}
func (r *Report) check(file, name string) {
	fail := func(message string) { r.Errors = append(r.Errors, name+": "+message) }
	if !namePattern.MatchString(name) {
		fail("folder name must be lowercase kebab-case")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		fail("cannot read SKILL.md: " + err.Error())
		return
	}
	header, body, ok := frontmatter(string(raw))
	if !ok {
		fail("SKILL.md missing valid YAML frontmatter")
		return
	}
	var fm struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Metadata    struct {
			Status string `yaml:"status"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(header), &fm); err != nil {
		fail("invalid YAML frontmatter: " + err.Error())
		return
	}
	if fm.Name == "" {
		fail("frontmatter missing 'name'")
	} else if fm.Name != name {
		fail(fmt.Sprintf("frontmatter name '%s' does not match folder name", fm.Name))
	}
	if strings.TrimSpace(fm.Description) == "" {
		fail("frontmatter missing 'description'")
	}
	status := fm.Metadata.Status
	switch status {
	case "official", "deprecated":
	case "draft":
		if fm.Description != "" && !strings.Contains(fm.Description, "[DRAFT]") {
			r.Warnings = append(r.Warnings, name+": metadata.status is 'draft' but description lacks '[DRAFT]' prefix")
		}
	case "":
		r.Warnings = append(r.Warnings, name+": metadata.status is not set (recommended: official|draft)")
		status = "unspecified"
	default:
		fail(fmt.Sprintf("invalid metadata.status '%s' (expected official|draft|deprecated)", status))
	}
	for _, link := range linkPattern.FindAllStringSubmatch(body, -1) {
		target := strings.TrimSpace(link[1])
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
			continue
		}
		clean, _, _ := strings.Cut(target, "#")
		if clean == "" {
			continue
		}
		resolved := clean
		if !filepath.IsAbs(clean) {
			resolved = filepath.Join(filepath.Dir(file), clean)
		}
		if _, err := os.Stat(resolved); err != nil {
			fail(fmt.Sprintf("broken relative link '%s' in SKILL.md", target))
		}
	}
	lines := strings.Count(string(raw), "\n") + 1
	if lines > 150 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%s: SKILL.md has %d lines (recommended <= 150; consider moving details to references/)", name, lines))
	}
	r.Skills = append(r.Skills, Skill{Name: name, Status: status, Lines: lines})
}
func frontmatter(raw string) (string, string, bool) {
	content := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return "", "", false
	}
	rest := content[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", "", false
	}
	tail := rest[end+4:]
	if tail != "" && !strings.HasPrefix(tail, "\n") {
		return "", "", false
	}
	return rest[:end], strings.TrimPrefix(tail, "\n"), true
}
