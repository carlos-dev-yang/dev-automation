package domain

// PRMergeRequest is a direct merge with an exact head. Bypass and queueing are
// deliberately not caller options; the provider must enforce repository rules.
type PRMergeRequest struct {
	PR      PRReadRequest `json:"pr"`
	HeadOID string        `json:"head_oid"`
	Method  string        `json:"method"`
}

func (r PRMergeRequest) Valid() bool {
	return r.PR.Repository.Valid() && r.PR.Number > 0 && validPROID(r.HeadOID) && (r.Method == "merge" || r.Method == "squash")
}

type PRMergeRecord struct {
	EffectID              EffectID                 `json:"effect_id"`
	RunID                 RunID                    `json:"run_id"`
	Actor                 string                   `json:"actor"`
	Command               AcceptancePublishCommand `json:"command"`
	Approval              AcceptancePublication    `json:"approval"`
	Status                string                   `json:"status"`
	FailureCode           string                   `json:"failure_code,omitempty"`
	Coverage              *CheckCoverageReceipt    `json:"coverage,omitempty"`
	Observation           *PRObservationReceipt    `json:"observation,omitempty"`
	CreatedAt             int64                    `json:"created_at"`
	ObservationActive     bool                     `json:"observation_active,omitempty"`
	ObservationSession    string                   `json:"observation_session,omitempty"`
	ObservationRequestID  string                   `json:"observation_request_id,omitempty"`
	ObservationConsumedID string                   `json:"observation_consumed_id,omitempty"`
}

func (r PRMergeRecord) ObservationPending() bool {
	return r.ObservationRequestID != "" && r.ObservationRequestID != r.ObservationConsumedID
}
func (r PRMergeRecord) Request() PRMergeRequest {
	return PRMergeRequest{PR: PRReadRequest{Repository: r.Approval.Link.Repository.Registration.Repository, Number: r.Approval.Link.PRNumber}, HeadOID: r.Command.CandidateOID, Method: r.Approval.Policy.Command.Definition.MergeStrategy}
}
