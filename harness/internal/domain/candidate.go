package domain

type CandidateObservation struct {
	Body           ArtifactRef `json:"body"`
	Target         Target      `json:"target"`
	Manifest       ArtifactRef `json:"manifest"`
	Report         ArtifactRef `json:"report"`
	Dirty          bool        `json:"dirty"`
	OwnershipKnown bool        `json:"ownership_known"`
}
type Candidate struct {
	StepID           StepID
	AttemptID        AttemptID
	PlanRevision     int64
	Generation       int64
	Target           Target
	Manifest, Report ArtifactRef
}
