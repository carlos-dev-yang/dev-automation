package domain

// PRRepository is a registered provider identity, not a URL supplied by a worker.
// ID survives name reuse; a rename requires explicit registration reconciliation.
type PRRepository struct {
	Provider string `json:"provider"`
	Host     string `json:"host"`
	ID       string `json:"id"`
	Owner    string `json:"owner"`
	Name     string `json:"name"`
}
type PRReadRequest struct {
	Repository PRRepository `json:"repository"`
	Number     int64        `json:"number"`
}
type PRState string

const (
	PROpen   PRState = "open"
	PRClosed PRState = "closed"
	PRMerged PRState = "merged"
)

type PRMergeability string

const (
	PRMergeUnknown  PRMergeability = "unknown"
	PRMergePossible PRMergeability = "possible"
	PRMergeConflict PRMergeability = "conflict"
)

// PRObservation contains provider facts at one instant. It is not acceptance,
// a protected-branch policy, a merge strategy, or permission to delete resources.
// A test merge OID must never stand in for an actual merge result.
type PRObservation struct {
	Repository       PRRepository   `json:"repository"`
	ID               string         `json:"id"`
	Number           int64          `json:"number"`
	URL              string         `json:"url"`
	State            PRState        `json:"state"`
	Draft            bool           `json:"draft"`
	HeadRepositoryID string         `json:"head_repository_id,omitempty"`
	HeadRef          string         `json:"head_ref"`
	HeadOID          string         `json:"head_oid"`
	BaseRef          string         `json:"base_ref"`
	BaseOID          string         `json:"base_oid"`
	Mergeability     PRMergeability `json:"mergeability"`
	TestMergeOID     string         `json:"test_merge_oid,omitempty"`
	ResultingOID     string         `json:"resulting_oid,omitempty"`
	MergedAt         int64          `json:"merged_at,omitempty"`
	ObservedAt       int64          `json:"observed_at"`
	ProviderVersion  string         `json:"provider_version"`
}

// PRReadFailure deliberately carries no response body, URL, or credentials.
// Inaccessible (including 404) is unknown, never proof that a PR is absent.
type PRReadFailure struct{ Code string }

func (e *PRReadFailure) Error() string { return "pr_read_" + e.Code }
func (e *PRReadFailure) Unwrap() error { return ErrEvidenceUnavailable }
