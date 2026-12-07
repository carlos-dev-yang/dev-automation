package domain

type CandidateObservation struct {
	PlanningContext *PlanningContext `json:"planning_context,omitempty"`
	Progress        *Candidate       `json:"progress,omitempty"`
	Body            ArtifactRef      `json:"body"`
	Target          Target           `json:"target"`
	Manifest        ArtifactRef      `json:"manifest"`
	Report          ArtifactRef      `json:"report"`
	Dirty           bool             `json:"dirty"`
	OwnershipKnown  bool             `json:"ownership_known"`
}
type Candidate struct {
	StepID       StepID      `json:"step_id"`
	AttemptID    AttemptID   `json:"attempt_id"`
	PlanRevision int64       `json:"plan_revision"`
	Generation   int64       `json:"generation"`
	Target       Target      `json:"target"`
	Manifest     ArtifactRef `json:"manifest"`
	Report       ArtifactRef `json:"report"`
}
