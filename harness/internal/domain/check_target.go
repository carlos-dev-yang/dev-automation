package domain

type PRCheckTargetRequest struct {
	PR      PRReadRequest `json:"pr"`
	HeadOID string        `json:"head_oid"`
	BaseOID string        `json:"base_oid"`
}

func (r PRCheckTargetRequest) Valid() bool {
	return r.PR.Repository.Valid() && r.PR.Number > 0 && validPROID(r.HeadOID) && validPROID(r.BaseOID)
}

func (r PRCheckTargetRequest) Matches(pr PRObservation) bool {
	return r.Valid() && pr.Valid() && pr.Repository == r.PR.Repository && pr.Number == r.PR.Number &&
		pr.State == PROpen && pr.HeadRepositoryID == r.PR.Repository.ID && pr.HeadOID == r.HeadOID &&
		pr.BaseOID == r.BaseOID && pr.Mergeability == PRMergePossible && validPROID(pr.TestMergeOID)
}

// PRCheckTargetObservation determines where to inspect checks. It proves
// neither required-check success nor server protection, approval or readiness.
type PRCheckTargetObservation struct {
	Version     string               `json:"version"`
	Request     PRCheckTargetRequest `json:"request"`
	Before      PRObservation        `json:"before"`
	After       PRObservation        `json:"after"`
	Head        CommitSignals        `json:"head"`
	TestMerge   CommitSignals        `json:"test_merge"`
	TargetOID   string               `json:"target_oid"`
	TargetKind  string               `json:"target_kind"`
	StartedAt   int64                `json:"started_at"`
	CompletedAt int64                `json:"completed_at"`
}

func (o PRCheckTargetObservation) Valid() bool {
	if o.Version != "github-check-target-v1" || o.StartedAt <= 0 || o.CompletedAt < o.StartedAt || !o.Request.Matches(o.Before) || !o.Request.Matches(o.After) ||
		o.Before.ID != o.After.ID || o.Before.HeadRef != o.After.HeadRef || o.Before.BaseRef != o.After.BaseRef || o.Before.Draft != o.After.Draft || o.Before.TestMergeOID != o.After.TestMergeOID ||
		!o.Head.Valid() || !o.TestMerge.Valid() || o.Head.Repository != o.Request.PR.Repository || o.TestMerge.Repository != o.Request.PR.Repository || o.Head.OID != o.Request.HeadOID || o.TestMerge.OID != o.Before.TestMergeOID {
		return false
	}
	if o.TestMerge.HasSignals() {
		return o.TargetKind == "test_merge" && o.TargetOID == o.TestMerge.OID
	}
	return o.TargetKind == "head" && o.TargetOID == o.Head.OID
}

func (o PRCheckTargetObservation) Selected() CommitSignals {
	if !o.Valid() {
		return CommitSignals{}
	}
	if o.TargetKind == "test_merge" {
		return o.TestMerge
	}
	return o.Head
}
