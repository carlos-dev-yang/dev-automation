package skillset

import (
	"bytes"
	"cmp"
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
)

// PackageFile transports immutable bytes, never host paths or execution authority.
type PackageFile struct {
	Skill string `json:"skill"`
	Path  string `json:"path"`
	Data  []byte `json:"data"`
}

func LoadPackage(ctx context.Context, files []PackageFile) (*Catalog, error) {
	if len(files) == 0 || len(files) > maxSnapshotFiles {
		return nil, domain.ErrInvalidRequest
	}
	source := snapshotSource{}
	total := 0
	for _, file := range files {
		if !namePattern.MatchString(file.Skill) || !referencePath(file.Path) || len(file.Data) > maxFileBytes {
			return nil, domain.ErrInvalidRequest
		}
		total += len(file.Data)
		if total > 64<<20 {
			return nil, domain.ErrInvalidRequest
		}
		if source[file.Skill] == nil {
			source[file.Skill] = map[string][]byte{}
		}
		if _, ok := source[file.Skill][file.Path]; ok {
			return nil, domain.ErrInvalidRequest
		}
		source[file.Skill][file.Path] = bytes.Clone(file.Data)
	}
	return Load(ctx, source)
}
func (c *Catalog) Package() []PackageFile {
	files := []PackageFile{}
	for _, skill := range c.skills {
		files = append(files, PackageFile{skill.skill.Name, "SKILL.md", bytes.Clone(skill.raw)})
		for path, content := range skill.references {
			files = append(files, PackageFile{skill.skill.Name, path, bytes.Clone(content)})
		}
	}
	slices.SortFunc(files, func(a, b PackageFile) int {
		if n := cmp.Compare(a.Skill, b.Skill); n != 0 {
			return n
		}
		return cmp.Compare(a.Path, b.Path)
	})
	return files
}
