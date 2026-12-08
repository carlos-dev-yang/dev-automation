package domain

// PreparationBlock is a durable preparation error tied to an existing batch.
// It neither changes the verification verdict nor grants additional work.
type PreparationBlock struct {
	BatchID string `json:"batch_id"`
	Code    string `json:"code"`
}
