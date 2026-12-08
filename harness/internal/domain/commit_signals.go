package domain

import "strings"

type CommitSignalsRequest struct {
	Repository PRRepository `json:"repository"`
	OID        string       `json:"oid"`
}

func (r CommitSignalsRequest) Valid() bool { return r.Repository.Valid() && validPROID(r.OID) }

// CommitStatus is the latest commit status for one context. It carries no
// trusted App identity and cannot replace a source-bound required check.
type CommitStatus struct {
	ID        int64  `json:"id"`
	Context   string `json:"context"`
	State     string `json:"state"`
	UpdatedAt int64  `json:"updated_at"`
}

func (s CommitStatus) Valid() bool {
	return s.ID > 0 && validCheckContext(s.Context) && s.UpdatedAt > 0 &&
		(s.State == "success" || s.State == "failure" || s.State == "error" || s.State == "pending")
}

// CommitSignals records check presence and the complete latest status list on
// one exact commit. HasChecks is not a success verdict or a complete check list.
// An empty non-nil Statuses list means observed absence; nil is unobserved.
type CommitSignals struct {
	Repository      PRRepository   `json:"repository"`
	OID             string         `json:"oid"`
	HasChecks       bool           `json:"has_checks"`
	Statuses        []CommitStatus `json:"statuses"`
	ObservedAt      int64          `json:"observed_at"`
	ProviderVersion string         `json:"provider_version"`
}

func (o CommitSignals) Valid() bool {
	if !(CommitSignalsRequest{Repository: o.Repository, OID: o.OID}).Valid() || o.Statuses == nil || len(o.Statuses) > 1000 || o.ObservedAt <= 0 || o.ProviderVersion == "" {
		return false
	}
	ids := map[int64]bool{}
	for i, s := range o.Statuses {
		if !s.Valid() || ids[s.ID] {
			return false
		}
		for _, prior := range o.Statuses[:i] {
			if strings.EqualFold(prior.Context, s.Context) {
				return false
			}
		}
		ids[s.ID] = true
	}
	return true
}

func (o CommitSignals) HasSignals() bool { return o.Valid() && (o.HasChecks || len(o.Statuses) > 0) }
