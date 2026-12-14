package domain

type DeliveredSkill struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	Hash    string `json:"hash"`
}
type Delivery struct {
	Offset     int              `json:"offset,omitempty"`
	Limit      int              `json:"limit,omitempty"`
	ReasonHash string           `json:"reason_hash,omitempty"`
	Reread     bool             `json:"reread,omitempty"`
	Kind       string           `json:"kind"`
	Request    string           `json:"request"`
	Bundle     string           `json:"bundle"`
	Input      string           `json:"input"`
	Path       string           `json:"path,omitempty"`
	Hash       string           `json:"hash"`
	Skills     []DeliveredSkill `json:"skills"`
	Bytes      int64            `json:"bytes"`
	Remaining  int64            `json:"remaining"`
	Managed    bool             `json:"managed"`
	Replay     bool             `json:"replay"`
}
