package domain

// Checkpoint is never an accepted candidate or integration proof.
type Checkpoint struct {
	Intent  string `json:"intent"`
	Version int64  `json:"version"`
	Tip     string `json:"tip"`
	OID     string `json:"oid,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Bytes   int64  `json:"bytes"`
}
