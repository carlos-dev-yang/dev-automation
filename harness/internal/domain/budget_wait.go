package domain

type BudgetDemand struct {
	Calls           int64 `json:"calls"`
	ModelTimeMillis int64 `json:"model_time_millis"`
	Gate            bool  `json:"gate"`
}
type BudgetWait struct {
	RunID         RunID        `json:"run_id"`
	PlanRevision  int64        `json:"plan_revision"`
	PausedVersion int64        `json:"paused_version"`
	StepID        StepID       `json:"step_id"`
	StepVersion   int64        `json:"step_version"`
	Demand        BudgetDemand `json:"demand"`
}
