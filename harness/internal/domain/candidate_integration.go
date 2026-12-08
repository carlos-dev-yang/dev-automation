package domain

import "path/filepath"

// CandidateIntegrationRequest pins the registered project and immutable commit
// objects. A mutable branch name is never an integration test target.
type CandidateIntegrationRequest struct {
	Project Project `json:"project"`
	HeadOID string  `json:"head_oid"`
	BaseOID string  `json:"base_oid"`
}

func (r CandidateIntegrationRequest) Valid() bool {
	return ValidProjectID(r.Project.ID) && scopeName.MatchString(r.Project.RepoID) && r.Project.Owner != "" && filepath.IsAbs(r.Project.RepoPath) && filepath.IsAbs(r.Project.CommonDir) && validPROID(r.HeadOID) && validPROID(r.BaseOID)
}

// CandidateIntegrationObservation proves only that the current base is already
// included in this exact candidate. It is not a merge or branch-protection proof.
type CandidateIntegrationObservation struct {
	ProjectID  string `json:"project_id"`
	RepoID     string `json:"repo_id"`
	HeadOID    string `json:"head_oid"`
	BaseOID    string `json:"base_oid"`
	TargetOID  string `json:"target_oid"`
	TreeOID    string `json:"tree_oid"`
	Relation   string `json:"relation"`
	ObservedAt int64  `json:"observed_at"`
}

func (o CandidateIntegrationObservation) Valid() bool {
	return ValidProjectID(o.ProjectID) && scopeName.MatchString(o.RepoID) && validPROID(o.HeadOID) && validPROID(o.BaseOID) && validPROID(o.TreeOID) && o.TargetOID == o.HeadOID && o.Relation == "head_contains_base" && o.ObservedAt > 0
}
