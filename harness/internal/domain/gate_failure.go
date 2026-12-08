package domain

// GateFailure describes a failed verification boundary (standalone gate or
// committed dev-feature work), not an approval to retry
// or proof that its evidence remains available. Recovery rechecks those facts.
type GateFailure struct {
	RunID         RunID            `json:"run_id"`
	StepID        StepID           `json:"step_id"`
	StepName      string           `json:"step_name"`
	PlanRevision  int64            `json:"plan_revision"`
	BatchID       string           `json:"batch_id"`
	BatchVersion  int64            `json:"batch_version"`
	Candidate     Candidate        `json:"candidate"`
	Result        EvaluationResult `json:"result"`
	Checks        []CheckResult    `json:"checks"`
	Reports       []ArtifactRef    `json:"reports,omitempty"`
	SourceChanged bool             `json:"source_changed"`
}
