package skillset

import (
	"bytes"
	"context"
	"slices"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

const maxSnapshotFiles = 4096

func saveBytes(ctx context.Context, store ports.EvidenceStore, data []byte) (domain.ArtifactRef, error) {
	stage, err := store.Stage(ctx, bytes.NewReader(data), maxFileBytes)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return store.Finalize(ctx, stage)
}
func (c *Catalog) SaveSnapshot(ctx context.Context, store ports.EvidenceStore) (domain.ArtifactRef, error) {
	manifest := domain.SkillSnapshot{SchemaVersion: "v2", Kind: "skills", Files: []domain.SkillSnapshotFile{}}
	count := 0
	for _, skill := range c.skills {
		count += 1 + len(skill.references)
	}
	if count == 0 || count > maxSnapshotFiles {
		return domain.ArtifactRef{}, domain.ErrInvalidRequest
	}
	for _, item := range c.skills {
		entries := make(map[string][]byte, len(item.references)+1)
		entries["SKILL.md"] = item.raw
		for path, data := range item.references {
			entries[path] = data
		}
		paths := make([]string, 0, len(entries))
		for path := range entries {
			paths = append(paths, path)
		}
		slices.Sort(paths)
		for _, path := range paths {
			ref, err := saveBytes(ctx, store, entries[path])
			if err != nil {
				return domain.ArtifactRef{}, err
			}
			manifest.Files = append(manifest.Files, domain.SkillSnapshotFile{Skill: item.skill.Name, Path: path, Content: ref})
		}
	}
	slices.SortFunc(manifest.Files, func(a, b domain.SkillSnapshotFile) int {
		return strings.Compare(a.Skill+"/"+a.Path, b.Skill+"/"+b.Path)
	})
	raw, err := domain.EncodeStrict(manifest)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return saveBytes(ctx, store, raw)
}
func LoadSnapshot(ctx context.Context, store ports.EvidenceStore, ref domain.ArtifactRef) (*Catalog, error) {
	raw, err := store.Read(ctx, ref)
	if err != nil {
		return nil, err
	}
	var manifest domain.SkillSnapshot
	if err := domain.DecodeStrict(raw, &manifest); err != nil {
		return nil, err
	}
	if manifest.SchemaVersion != "v2" || manifest.Kind != "skills" || len(manifest.Files) == 0 || len(manifest.Files) > maxSnapshotFiles {
		return nil, domain.ErrInvalidRequest
	}
	source := snapshotSource{}
	total := int64(0)
	for _, entry := range manifest.Files {
		if !namePattern.MatchString(entry.Skill) || !referencePath(entry.Path) || !entry.Content.Valid() || entry.Content.Size > maxFileBytes {
			return nil, domain.ErrInvalidRequest
		}
		total += entry.Content.Size
		if total > 64<<20 {
			return nil, domain.ErrInvalidRequest
		}
		if source[entry.Skill] == nil {
			source[entry.Skill] = map[string][]byte{}
		}
		if _, exists := source[entry.Skill][entry.Path]; exists {
			return nil, domain.ErrInvalidRequest
		}
		data, err := store.Read(ctx, entry.Content)
		if err != nil {
			return nil, err
		}
		source[entry.Skill][entry.Path] = data
	}
	catalog, err := Load(ctx, source)
	if err != nil {
		return nil, err
	}
	catalog.snapshotID = ref.ID
	return catalog, nil
}

type snapshotSource map[string]map[string][]byte

func (s snapshotSource) Names() ([]string, error) {
	names := make([]string, 0, len(s))
	for name := range s {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}
func (s snapshotSource) Files(name string) ([]string, error) {
	paths := make([]string, 0, len(s[name]))
	for path := range s[name] {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths, nil
}
func (s snapshotSource) Read(name, path string) ([]byte, error) {
	data, ok := s[name][path]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return bytes.Clone(data), nil
}
