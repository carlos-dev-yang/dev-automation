package domain

// DevelopmentSource freezes the proposal reviewed at Gate 0. This is provenance,
// not an approval: only the kernel may authorize activation against durable state.
type DevelopmentSource struct {
	PlanningSnapshot ArtifactRef     `json:"planning_snapshot"`
	Frame            PlanningContext `json:"frame"`
	Blueprint        PlanningContext `json:"blueprint"`
	GateBatchID      string          `json:"gate_batch_id"`
	GateBatchVersion int64           `json:"gate_batch_version"`
}

func (s *DevelopmentSource) Valid(revision int64) bool {
	if s == nil || !s.PlanningSnapshot.Valid() || s.GateBatchID == "" || s.GateBatchVersion <= 0 || revision <= 0 {
		return false
	}
	binding := &ExecutionBinding{StepID: "", PlanRevision: revision}
	return s.Frame.ValidFor(binding) && s.Blueprint.ValidFor(binding) && s.Frame.Candidate.StepID != s.Blueprint.Candidate.StepID
}
