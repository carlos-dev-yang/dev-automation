package skillset

import (
	"bytes"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
)

type catalogSkill struct {
	raw        []byte
	skill      Skill
	references map[string][]byte
}
type Catalog struct {
	skills     []catalogSkill
	snapshotID string
}

func Load(ctx context.Context, source Source) (*Catalog, error) {
	names, err := source.Names()
	if err != nil {
		return nil, err
	}
	catalog := &Catalog{}
	total := 0
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item, err := loadSkill(source, name)
		if err != nil {
			return nil, err
		}
		total += len(item.raw)
		for _, content := range item.references {
			total += len(content)
		}
		if total > 64<<20 {
			return nil, domain.ErrInvalidRequest
		}
		catalog.skills = append(catalog.skills, item)
	}
	after, err := source.Names()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, after) {
		return nil, domain.ErrConflict
	}
	return catalog, nil
}
func loadSkill(source Source, name string) (catalogSkill, error) {
	var result catalogSkill
	paths, err := source.Files(name)
	if err != nil {
		return result, err
	}
	if len(paths) > 1024 {
		return result, domain.ErrInvalidRequest
	}
	total := 0
	data := map[string][]byte{}
	for _, path := range paths {
		content, err := source.Read(name, path)
		if err != nil {
			return result, err
		}
		total += len(content)
		if total > 16<<20 {
			return result, domain.ErrInvalidRequest
		}
		data[path] = bytes.Clone(content)
	}
	// Compare the bytes used for identity, not only mtime or length.
	after, err := source.Files(name)
	if err != nil {
		return result, err
	}
	if !slices.Equal(paths, after) {
		return result, domain.ErrConflict
	}
	for _, path := range paths {
		current, err := source.Read(name, path)
		if err != nil {
			return result, err
		}
		if !bytes.Equal(current, data[path]) {
			return result, domain.ErrConflict
		}
	}
	parsed, err := Parse(name, data["SKILL.md"])
	if err != nil {
		return result, err
	}
	result.raw = bytes.Clone(data["SKILL.md"])
	delete(data, "SKILL.md")
	result.skill = parsed
	result.references = data
	return result, nil
}
func (c *Catalog) Skills() []Skill {
	result := make([]Skill, 0, len(c.skills))
	for _, item := range c.skills {
		skill := item.skill
		skill.Metadata.Scopes = slices.Clone(skill.Metadata.Scopes)
		skill.Metadata.Roles = slices.Clone(skill.Metadata.Roles)
		skill.Metadata.Stages = slices.Clone(skill.Metadata.Stages)
		skill.Metadata.ServiceTypes = slices.Clone(skill.Metadata.ServiceTypes)
		skill.Metadata.Extra = nil
		skill.AllowedTools = slices.Clone(skill.AllowedTools)
		result = append(result, skill)
	}
	return result
}
