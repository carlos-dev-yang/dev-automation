package domain

import "strings"

type PRCreateCommand struct {
	CommandID          string `json:"command_id"`
	ExpectedRunVersion int64  `json:"expected_run_version"`
	RemoteID           string `json:"remote_id"`
	CandidateOID       string `json:"candidate_oid"`
	Title              string `json:"title"`
	Body               string `json:"body"`
	Reason             string `json:"reason"`
}

func (c PRCreateCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || c.ExpectedRunVersion <= 0 || !scopeName.MatchString(c.RemoteID) || !validPROID(c.CandidateOID) || !validPRDraftContent(c.Title, c.Body) || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	return nil
}

type PRCreation struct {
	EffectID              EffectID           `json:"effect_id"`
	RunID                 RunID              `json:"run_id"`
	Actor                 string             `json:"actor"`
	Command               PRCreateCommand    `json:"command"`
	Repository            PRRepositoryRecord `json:"repository"`
	Project               Project            `json:"project"`
	PlanRevision          int64              `json:"plan_revision"`
	Candidate             Candidate          `json:"candidate"`
	BatchID               string             `json:"batch_id"`
	ContractHash          string             `json:"contract_hash"`
	Status                string             `json:"status"`
	FailureCode           string             `json:"failure_code,omitempty"`
	Observation           *PRObservation     `json:"observation,omitempty"`
	AlreadyExists         bool               `json:"already_exists"`
	ObservationActive     bool               `json:"observation_active"`
	ObservationSession    string             `json:"observation_session,omitempty"`
	ObservationRequestID  string             `json:"observation_request_id,omitempty"`
	ObservationConsumedID string             `json:"observation_consumed_id,omitempty"`
	ReceiptID             string             `json:"receipt_id"`
	CreatedAt             int64              `json:"created_at"`
}

func (r PRCreation) ObservationPending() bool {
	return r.ObservationRequestID != "" && r.ObservationRequestID != r.ObservationConsumedID
}
func (r PRCreation) DraftRequest() PRDraftRequest {
	return PRDraftRequest{Lookup: PRLookupRequest{Repository: r.Repository.Registration.Repository, RunID: r.RunID, BaseRef: strings.TrimPrefix(r.Repository.Remote.Registration.StableRef, "refs/heads/")}, HeadOID: r.Command.CandidateOID, Title: r.Command.Title, Body: r.Command.Body}
}
