package domain

const RunEventPageSize = 100

type RunEventQuery struct {
	AfterSequence int64 `json:"after_sequence"`
}

// EventNotice is a notification pointer, not an internal evidence/log export.
type EventNotice struct {
	Sequence  int64  `json:"sequence"`
	RunID     RunID  `json:"run_id"`
	Kind      string `json:"kind"`
	EntityID  string `json:"entity_id"`
	CreatedAt int64  `json:"created_at"`
}

type RunEventPage struct {
	RunID         RunID         `json:"run_id"`
	AfterSequence int64         `json:"after_sequence"`
	NextSequence  int64         `json:"next_sequence"`
	HasMore       bool          `json:"has_more"`
	Events        []EventNotice `json:"events"`
}
