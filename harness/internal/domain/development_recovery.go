package domain

// DevelopmentRecoverySource records a failed boundary and its immediate parent.
// It grants neither an accepted progress baseline nor permission to execute.
type DevelopmentRecoverySource struct {
	ParentSnapshot  ArtifactRef `json:"parent_snapshot"`
	ParentRevision  int64       `json:"parent_revision"`
	Sequence        int         `json:"sequence"`
	OriginStep      string      `json:"origin_step"`
	ExecutedThrough string      `json:"executed_through"`
	Failure         GateFailure `json:"failure"`
}

func (s *DevelopmentRecoverySource) Valid(run RunID, revision, planningRevision int64) bool {
	if s == nil || !s.ParentSnapshot.Valid() || s.ParentRevision <= planningRevision || s.ParentRevision != revision-1 || s.Sequence <= 0 || int64(s.Sequence) > s.ParentRevision-planningRevision || s.OriginStep == "" || s.ExecutedThrough == "" {
		return false
	}
	f := s.Failure
	if run == "" || f.RunID != run || f.StepID == "" || f.StepName == "" || f.PlanRevision != s.ParentRevision || f.BatchID == "" || f.BatchVersion <= 0 || !f.Result.Result.Valid() || f.Result.Result == Pass || f.SourceChanged {
		return false
	}
	return validRecoveryCandidate(f) && validRecoveryEvidence(f)
}

func validRecoveryCandidate(f GateFailure) bool {
	c := f.Candidate
	return c.StepID == f.StepID && c.AttemptID != "" && c.PlanRevision == f.PlanRevision && c.Generation > 0 && c.Target.Valid() && c.Target.Kind == TargetCommit && c.Manifest.Valid() && c.Report.Valid()
}

func validRecoveryEvidence(f GateFailure) bool {
	if f.Checks == nil {
		return false
	}
	for _, check := range f.Checks {
		if check.ID == "" || !check.Target.Equal(f.Candidate.Target) || !check.Verdict.Valid() || !check.Output.Valid() || check.SourceChanged {
			return false
		}
	}
	for _, ref := range f.Reports {
		if !ref.Valid() {
			return false
		}
	}
	return true
}

func (s *DevelopmentRecoverySource) EvidenceRefs() []ArtifactRef {
	if s == nil {
		return nil
	}
	refs := []ArtifactRef{s.ParentSnapshot, s.Failure.Candidate.Manifest, s.Failure.Candidate.Report}
	for _, check := range s.Failure.Checks {
		refs = append(refs, check.Output)
	}
	return append(refs, s.Failure.Reports...)
}

func (c ExecutionContract) validDevelopmentSource() bool {
	if c.Development == nil {
		return c.Recovery == nil
	}
	if c.Workflow != "dev-feature" {
		return false
	}
	if c.Recovery == nil {
		return c.Development.Valid(c.PlanRevision - 1)
	}
	original := c.Development.Blueprint.Candidate.PlanRevision
	return c.Development.Valid(original) && c.Recovery.Valid(c.RunID, c.PlanRevision, original)
}
