package domain

// Frame records a bounded planning proposal. Validation is not approval.
type Frame struct {
	SchemaVersion       string   `json:"schema_version"`
	RunID               RunID    `json:"run_id"`
	PlanRevision        int64    `json:"plan_revision"`
	Goals               []string `json:"goals"`
	AcceptanceCriteria  []string `json:"acceptance_criteria"`
	Constraints         []string `json:"constraints"`
	UnresolvedDecisions []string `json:"unresolved_decisions"`
}

// PlanningContext carries an accepted predecessor's public artifact, never
// the planner's conversation or an evaluator's private input.
type PlanningContext struct {
	Candidate Candidate   `json:"candidate"`
	Body      ArtifactRef `json:"body"`
}

func (p *PlanningContext) Equal(other *PlanningContext) bool {
	if p == nil || other == nil {
		return p == nil && other == nil
	}
	return p.Body == other.Body && sameCandidateAuthority(&p.Candidate, &other.Candidate)
}
func (p *PlanningContext) ValidFor(b *ExecutionBinding) bool {
	if p == nil {
		return true
	}
	c := p.Candidate
	return b != nil && c.StepID != "" && c.StepID != b.StepID && c.AttemptID != "" && c.PlanRevision == b.PlanRevision && c.Generation > 0 && c.Manifest.Valid() && c.Report.Valid() && p.Body.Valid() && c.Target.Valid() && c.Target.Kind == TargetArtifact && c.Target.Artifact.ID == p.Body.ID && c.Target.Artifact.ContentHash == p.Body.Hash
}
