package domain

// RemoteCommitRequest addresses an immutable object, never a moving branch.
type RemoteCommitRequest struct {
	Repository PRRepository `json:"repository"`
	OID        string       `json:"oid"`
}

func (r RemoteCommitRequest) Valid() bool { return r.Repository.Valid() && validPROID(r.OID) }

// RemoteCommitObservation preserves ordered parents and the actual tree. It is
// not by itself proof of a PR merge or that the tree passed local verification.
type RemoteCommitObservation struct {
	Repository      PRRepository `json:"repository"`
	OID             string       `json:"oid"`
	TreeOID         string       `json:"tree_oid"`
	Parents         []string     `json:"parents"`
	ObservedAt      int64        `json:"observed_at"`
	ProviderVersion string       `json:"provider_version"`
}

func (o RemoteCommitObservation) Valid() bool {
	if !o.Repository.Valid() || !validPROID(o.OID) || !validPROID(o.TreeOID) || o.Parents == nil || len(o.Parents) > 16 || o.ObservedAt <= 0 || o.ProviderVersion == "" {
		return false
	}
	seen := map[string]bool{}
	for _, parent := range o.Parents {
		if !validPROID(parent) || parent == o.OID || seen[parent] {
			return false
		}
		seen[parent] = true
	}
	return true
}
