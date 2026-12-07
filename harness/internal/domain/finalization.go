package domain

type Finalization struct {
	RunID         RunID
	EffectID      EffectID
	PolicyVersion string
	Status        string
	Blocker       string
	Manifest      ArtifactRef
}
