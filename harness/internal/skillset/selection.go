package skillset

import (
	"bytes"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
	"sort"
	"strings"
)

var ErrBundleBudget = domain.ErrInputBudget

type Query struct {
	AutoSelect                                        bool
	Role, Stage, Project, Stack, ServiceType, Channel string
	RequiredIDs                                       []string
	ContextBudgetBytes                                int
}
type SelectedSkill struct {
	BodyHash string `json:"body_hash,omitempty"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Hash     string `json:"hash"`
	Reason   string `json:"reason"`
}
type Reference struct {
	Skill string `json:"skill"`
	Path  string `json:"path"`
	Hash  string `json:"hash"`
	Size  int    `json:"size"`
}
type Bundle struct {
	SourceSnapshotID string          `json:"source_snapshot_id"`
	SchemaVersion    string          `json:"schema_version"`
	ID               string          `json:"id"`
	SelectionVersion string          `json:"selection_version"`
	Skills           []SelectedSkill `json:"skills"`
	Must             string          `json:"must"`
	References       []Reference     `json:"references"`
	Warnings         []string        `json:"warnings"`
	bodies           map[string][]byte
}

func (b Bundle) ReadReference(skill, path string) ([]byte, error) {
	if !namePattern.MatchString(skill) || !referencePath(path) {
		return nil, domain.ErrInvalidRequest
	}
	data, ok := b.bodies[skill+"/"+path]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return bytes.Clone(data), nil
}
func eligible(s Skill, q Query) bool {
	if s.Metadata.Status == "deprecated" || (q.Channel == "prod" && s.Metadata.Status != "official") {
		return false
	}
	if len(s.Metadata.ServiceTypes) > 0 && !slices.Contains(s.Metadata.ServiceTypes, q.ServiceType) {
		return false
	}
	if !slices.Contains(q.RequiredIDs, s.Name) && len(s.Metadata.Roles) > 0 && q.Role != "" && !slices.Contains(s.Metadata.Roles, q.Role) {
		return false
	}
	if len(s.Metadata.Stages) > 0 && q.Stage != "" && !slices.Contains(s.Metadata.Stages, q.Stage) {
		return false
	}
	for _, filter := range []struct{ prefix, value string }{{"project:", q.Project}, {"stack:", q.Stack}} {
		present, match := false, false
		for _, scope := range s.Metadata.Scopes {
			if strings.HasPrefix(scope, filter.prefix) {
				present = true
				match = match || scope == filter.prefix+filter.value
			}
		}
		if present && !match {
			return false
		}
	}
	return true
}
func (c *Catalog) Select(q Query) (Bundle, error) {
	b := Bundle{SourceSnapshotID: c.snapshotID, SchemaVersion: "v2", SelectionVersion: "explicit-v2", Skills: []SelectedSkill{}, References: []Reference{}, Warnings: []string{}, bodies: map[string][]byte{}}
	if (q.Channel != "dev" && q.Channel != "prod") || q.ContextBudgetBytes <= 0 || q.ContextBudgetBytes > 4<<20 {
		return b, domain.ErrInvalidRequest
	}
	candidates := make([]catalogSkill, 0, len(c.skills))
	found := map[string]bool{}
	for _, item := range c.skills {
		if eligible(item.skill, q) {
			candidates = append(candidates, item)
			found[item.skill.Name] = true
		}
	}
	for _, id := range q.RequiredIDs {
		if !found[id] {
			return b, domain.ErrUnsupported
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, z := slices.Contains(q.RequiredIDs, candidates[i].skill.Name), slices.Contains(q.RequiredIDs, candidates[j].skill.Name)
		if a != z {
			return a
		}
		left, right := rank(candidates[i].skill), rank(candidates[j].skill)
		if left != right {
			return left > right
		}
		return candidates[i].skill.Name < candidates[j].skill.Name
	})
	for _, item := range candidates {
		required := slices.Contains(q.RequiredIDs, item.skill.Name)
		if !required && !q.AutoSelect {
			continue
		}
		// General skills without a role are explicitly selected, never attached to every task.
		if !required && len(item.skill.Metadata.Roles) == 0 {
			continue
		}
		block := "\n## " + item.skill.Name + "\n\n" + item.skill.Body + "\n"
		if len(b.Must)+len(block) > q.ContextBudgetBytes {
			if required {
				return Bundle{}, ErrBundleBudget
			}
			b.Warnings = append(b.Warnings, "omitted optional skill: "+item.skill.Name)
			continue
		}
		reason := "applicable role and scope"
		if required {
			reason = "workflow required"
		}
		b.Must += block
		b.Skills = append(b.Skills, SelectedSkill{BodyHash: hash([]byte(item.skill.Body)), Name: item.skill.Name, Version: item.skill.Metadata.Version, Hash: item.skill.Hash, Reason: reason})
		paths := make([]string, 0, len(item.references))
		for path := range item.references {
			paths = append(paths, path)
		}
		slices.Sort(paths)
		for _, path := range paths {
			data := item.references[path]
			b.References = append(b.References, Reference{Skill: item.skill.Name, Path: path, Hash: hash(data), Size: len(data)})
			b.bodies[item.skill.Name+"/"+path] = bytes.Clone(data)
		}
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return Bundle{}, err
	}
	b.ID = hash(raw)
	return b, nil
}

func rank(s Skill) int {
	score := 0
	for _, scope := range s.Metadata.Scopes {
		switch {
		case strings.HasPrefix(scope, "project:"):
			score = max(score, 30)
		case strings.HasPrefix(scope, "stack:"):
			score = max(score, 20)
		case scope == "core":
			score = max(score, 10)
		}
	}
	return score
}

// Verify checks the immutable content identity and every frozen reference body.
func (b Bundle) Verify() error {
	expected := b.ID
	b.ID = ""
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if expected == "" || hash(data) != expected {
		return domain.ErrEvidenceUnavailable
	}
	for _, reference := range b.References {
		data, err := b.ReadReference(reference.Skill, reference.Path)
		if err != nil || len(data) != reference.Size || hash(data) != reference.Hash {
			return domain.ErrEvidenceUnavailable
		}
	}
	return nil
}

func WorkflowQuery(project string, step domain.WorkflowStep, role domain.RolePolicy) Query {
	stage := "stage-2"
	switch role.Mode {
	case "plan":
		stage = "stage-1"
	case "evaluate":
		stage = "stage-3-a"
		if slices.Index(step.RequiredRoles, role.Role) > 0 {
			stage = "stage-3-b"
		}
	case "work":
		if slices.Contains(role.RequiredSkills, "ops-skill-evolution") {
			stage = "stage-4"
		}
	}
	return Query{Role: role.Role, Stage: stage, Project: project, Channel: "prod", RequiredIDs: role.RequiredSkills, ContextBudgetBytes: role.ContextBudgetBytes}
}
