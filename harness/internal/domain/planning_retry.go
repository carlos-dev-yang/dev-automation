package domain

type PlanningRetryCommand struct {
	CommandID       string `json:"command_id"`
	ExpectedVersion int64  `json:"expected_version"`
	StepID          StepID `json:"step_id"`
	Reason          string `json:"reason"`
}
type PlanningRetrySource struct {
	Command        PlanningRetryCommand `json:"command"`
	Actor          string               `json:"actor"`
	Count          int                  `json:"count"`
	ParentRevision int64                `json:"parent_revision"`
	ParentSnapshot ArtifactRef          `json:"parent_snapshot"`
	Failure        GateFailure          `json:"failure"`
}

func (s PlanningRetrySource) Valid(id RunID, revision int64) bool {
	return s.Count > 0 && s.Count <= 3 && s.ParentRevision > 0 && s.ParentRevision < revision && s.ParentSnapshot.Valid() && s.Failure.RunID == id && s.Failure.PlanRevision == s.ParentRevision && s.Failure.StepID == s.Command.StepID && s.Failure.BatchID != "" && s.Failure.Result.Result.Valid() && s.Failure.Result.Result != Pass && s.Command.CommandID != "" && s.Command.ExpectedVersion > 0 && s.Command.Reason != ""
}

func (s *PlanningRetrySource) EvidenceRefs() []ArtifactRef {
	if s == nil {
		return nil
	}
	refs := []ArtifactRef{s.ParentSnapshot}
	seen := map[string]bool{s.ParentSnapshot.ID: true}
	add := func(ref ArtifactRef) {
		if ref.Valid() && !seen[ref.ID] {
			refs = append(refs, ref)
			seen[ref.ID] = true
		}
	}
	add(s.Failure.Candidate.Manifest)
	add(s.Failure.Candidate.Report)
	for _, ref := range s.Failure.Reports {
		add(ref)
	}
	for _, check := range s.Failure.Checks {
		add(check.Output)
	}
	return refs
}
