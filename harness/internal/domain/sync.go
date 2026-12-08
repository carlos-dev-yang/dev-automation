package domain

// RemoteRefObservation is a point-in-time read, not a protected-branch verdict.
// An absent ref is distinct from a failed/unavailable remote observation.
type RemoteRefObservation struct {
	Exists bool   `json:"exists"`
	OID    string `json:"oid"`
}

// SyncNotSent is emitted only before dispatch. Any error after dispatch requires
// remote observation; it must never trigger an unconditional write retry.
type SyncNotSent struct{ Cause error }

func (e *SyncNotSent) Error() string { return "sync rejected before dispatch" }
func (e *SyncNotSent) Unwrap() error { return e.Cause }
