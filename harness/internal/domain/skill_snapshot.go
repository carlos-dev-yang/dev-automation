package domain

type SkillSnapshotFile struct {
	Skill   string      `json:"skill"`
	Path    string      `json:"path"`
	Content ArtifactRef `json:"content"`
}
type SkillSnapshot struct {
	SchemaVersion string              `json:"schema_version"`
	Kind          string              `json:"kind"`
	Files         []SkillSnapshotFile `json:"files"`
}
