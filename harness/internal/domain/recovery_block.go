package domain

// RecoveryBlock is the durable preparation error for one failed batch. It does
// not replace the verification failure and does not grant another repair attempt.
type RecoveryBlock struct {
	BatchID string `json:"batch_id"`
	Code    string `json:"code"`
}
