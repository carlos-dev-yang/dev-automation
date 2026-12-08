package domain

// RemoteMergeObservation relates an already-merged PR to a validated candidate.
// Partial facts survive a failed confirmation. A confirmed relation authorizes
// only the owning Run's preserved local residue cleanup, not a remote write,
// a new completion goal, or a protected-baseline claim.
type RemoteMergeObservation struct {
	Version     string                           `json:"version"`
	RunID       RunID                            `json:"run_id"`
	Actor       string                           `json:"actor"`
	Project     Project                          `json:"project"`
	Link        PRLink                           `json:"link"`
	Before      PRObservation                    `json:"before"`
	Commit      *RemoteCommitObservation         `json:"commit,omitempty"`
	Integration *CandidateIntegrationObservation `json:"integration,omitempty"`
	After       *PRObservation                   `json:"after,omitempty"`
	FailureCode string                           `json:"failure_code,omitempty"`
	ObservedAt  int64                            `json:"observed_at"`
}

func (r RemoteMergeObservation) Confirmed() bool {
	l := r.Link
	if !r.authorityBound() {
		return false
	}
	if r.Commit == nil || !r.Commit.Valid() || r.Integration == nil || !r.Integration.Valid() || r.After == nil || !r.matchesPR(r.Before) || !r.matchesPR(*r.After) {
		return false
	}
	c, i := r.Commit, r.Integration
	if c.Repository != l.Repository.Registration.Repository || c.OID != r.Before.ResultingOID || r.After.ResultingOID != c.OID || r.Before.MergedAt != r.After.MergedAt || c.TreeOID != i.TreeOID || len(c.Parents) < 1 || len(c.Parents) > 2 {
		return false
	}
	if len(c.Parents) == 2 && c.Parents[1] != l.Candidate.Target.Commit.OID {
		return false
	}
	return i.HeadOID == l.Candidate.Target.Commit.OID && i.BaseOID == c.Parents[0] && i.ProjectID == r.Project.ID && i.RepoID == r.Project.RepoID && (CandidateIntegrationRequest{Project: r.Project, HeadOID: i.HeadOID, BaseOID: i.BaseOID}).Valid()
}
func (r RemoteMergeObservation) matchesPR(o PRObservation) bool {
	l := r.Link
	return o.Valid() && o.State == PRMerged && !o.Draft && o.Repository == l.Repository.Registration.Repository && o.ID == l.PRID && o.Number == l.PRNumber && o.HeadRepositoryID == o.Repository.ID && o.HeadOID == l.Candidate.Target.Commit.OID && o.HeadRef == "codex/"+string(r.RunID) && "refs/heads/"+o.BaseRef == l.Repository.Remote.Registration.StableRef
}

func (r RemoteMergeObservation) authorityBound() bool {
	l := r.Link
	if r.Version != "remote-tree-v1" || r.FailureCode != "" || r.ObservedAt <= 0 || r.RunID == "" || l.RunID != r.RunID || r.Actor == "" || l.Actor != r.Actor || r.Project.Owner != r.Actor || l.BatchID == "" || l.ContractHash == "" || l.PlanRevision != l.Candidate.PlanRevision {
		return false
	}
	if !l.Candidate.Target.Valid() || l.Candidate.Target.Kind != TargetCommit || l.Candidate.Target.Commit.RepoID != r.Project.RepoID || !l.Repository.Registration.Valid() || l.Repository.Registration.ProjectID != r.Project.ID || l.Repository.Owner != r.Actor || l.Repository.Remote.Owner != r.Actor || !l.Repository.Registration.Repository.MatchesEndpoint(l.Repository.Remote.Registration.Endpoint) {
		return false
	}
	return true
}
