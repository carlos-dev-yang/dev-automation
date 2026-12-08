package domain

// CurrentCheckRequest selects the provider's current named check at a fixed
// commit and trusted App. It does not accept a caller-selected historical ID.
type CurrentCheckRequest struct {
	Repository PRRepository `json:"repository"`
	HeadOID    string       `json:"head_oid"`
	Check      TrustedCheck `json:"check"`
}

func (r CurrentCheckRequest) Valid() bool {
	return r.Repository.Valid() && validPROID(r.HeadOID) && r.Check.Valid()
}
