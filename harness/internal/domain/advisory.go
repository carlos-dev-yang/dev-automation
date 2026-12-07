package domain

// AdvisoryCheck is an informational observation of in-progress work. It never
// identifies an accepted candidate or supplies an EvaluationBatch result.
type AdvisoryCheck struct {
	ID            EffectID     `json:"id"`
	RunID         RunID        `json:"run_id"`
	AttemptID     AttemptID    `json:"attempt_id"`
	CommandID     string       `json:"command_id"`
	CheckID       string       `json:"check_id"`
	PolicyVersion string       `json:"policy_version"`
	Status        string       `json:"status"`
	Result        *CheckResult `json:"result,omitempty"`
}
