package skillset

import (
	"bytes"
	"context"
	"slices"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type bundleRecord struct {
	SchemaVersion    string             `json:"schema_version"`
	Kind             string             `json:"kind"`
	ID               string             `json:"id"`
	SelectionVersion string             `json:"selection_version"`
	Source           domain.ArtifactRef `json:"source"`
	Must             domain.ArtifactRef `json:"must"`
	Skills           []SelectedSkill    `json:"skills"`
	References       []Reference        `json:"references"`
	Warnings         []string           `json:"warnings"`
}

func SaveBundle(ctx context.Context, store ports.EvidenceStore, source domain.ArtifactRef, bundle Bundle) (domain.ArtifactRef, error) {
	if !source.Valid() || bundle.SourceSnapshotID != source.ID {
		return domain.ArtifactRef{}, domain.ErrEvidenceUnavailable
	}
	if err := bundle.Verify(); err != nil {
		return domain.ArtifactRef{}, err
	}
	catalog, err := LoadSnapshot(ctx, store, source)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	if _, err := catalog.restoreBundle(bundle); err != nil {
		return domain.ArtifactRef{}, err
	}
	stage, err := store.Stage(ctx, bytes.NewReader([]byte(bundle.Must)), 4<<20)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	must, err := store.Finalize(ctx, stage)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	record := bundleRecord{SchemaVersion: "v2", Kind: "skill_bundle", ID: bundle.ID, SelectionVersion: bundle.SelectionVersion, Source: source, Must: must, Skills: bundle.Skills, References: bundle.References, Warnings: bundle.Warnings}
	raw, err := domain.EncodeStrict(record)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return saveBytes(ctx, store, raw)
}
func LoadBundle(ctx context.Context, store ports.EvidenceStore, ref domain.ArtifactRef) (Bundle, error) {
	raw, err := store.Read(ctx, ref)
	if err != nil {
		return Bundle{}, err
	}
	var record bundleRecord
	if err := domain.DecodeStrict(raw, &record); err != nil {
		return Bundle{}, err
	}
	if record.SchemaVersion != "v2" || record.Kind != "skill_bundle" || (record.SelectionVersion != "deterministic-v1" && record.SelectionVersion != "explicit-v2") || !record.Source.Valid() || !record.Must.Valid() || record.Must.Size > 4<<20 {
		return Bundle{}, domain.ErrInvalidRequest
	}
	must, err := store.Read(ctx, record.Must)
	if err != nil {
		return Bundle{}, err
	}
	catalog, err := LoadSnapshot(ctx, store, record.Source)
	if err != nil {
		return Bundle{}, err
	}
	bundle := Bundle{SchemaVersion: record.SchemaVersion, ID: record.ID, SelectionVersion: record.SelectionVersion, SourceSnapshotID: record.Source.ID, Skills: record.Skills, Must: string(must), References: record.References, Warnings: record.Warnings}
	return catalog.restoreBundle(bundle)
}
func (c *Catalog) restoreBundle(bundle Bundle) (Bundle, error) {
	if bundle.SourceSnapshotID != c.snapshotID {
		return Bundle{}, domain.ErrEvidenceUnavailable
	}
	available := map[string]catalogSkill{}
	for _, item := range c.skills {
		available[item.skill.Name] = item
	}
	seen := map[string]bool{}
	references := []Reference{}
	must := ""
	bundle.bodies = map[string][]byte{}
	for _, selected := range bundle.Skills {
		item, ok := available[selected.Name]
		if (bundle.SelectionVersion == "explicit-v2" && selected.BodyHash != hash([]byte(item.skill.Body))) || !ok || seen[selected.Name] || item.skill.Hash != selected.Hash || item.skill.Metadata.Version != selected.Version {
			return Bundle{}, domain.ErrEvidenceUnavailable
		}
		seen[selected.Name] = true
		must += "\n## " + selected.Name + "\n\n" + item.skill.Body + "\n"
		paths := make([]string, 0, len(item.references))
		for path := range item.references {
			paths = append(paths, path)
		}
		slices.Sort(paths)
		for _, path := range paths {
			data := item.references[path]
			references = append(references, Reference{Skill: selected.Name, Path: path, Hash: hash(data), Size: len(data)})
			bundle.bodies[selected.Name+"/"+path] = bytes.Clone(data)
		}
	}
	if must != bundle.Must || !slices.Equal(references, bundle.References) {
		return Bundle{}, domain.ErrEvidenceUnavailable
	}
	if err := bundle.Verify(); err != nil {
		return Bundle{}, err
	}
	return bundle, nil
}
