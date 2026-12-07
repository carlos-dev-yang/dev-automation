package domain

type Finalization struct {
	Version        int64
	NextEligibleAt int64
	CompletedAt    int64
	RunID          RunID
	EffectID       EffectID
	PolicyVersion  string
	Status         string
	Blocker        string
	Manifest       ArtifactRef
}
