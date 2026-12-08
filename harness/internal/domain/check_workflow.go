package domain

import "slices"

// CheckWorkflowOrigin ties an Actions check to a named workflow's latest run
// and a job in the currently observed attempt. It is not merge authorization.
type CheckWorkflowOrigin struct {
	WorkflowID int64  `json:"workflow_id"`
	RunID      int64  `json:"run_id"`
	RunNumber  int64  `json:"run_number"`
	Attempt    int64  `json:"attempt"`
	SuiteID    int64  `json:"suite_id"`
	CheckID    int64  `json:"check_id"`
	JobID      int64  `json:"job_id"`
	Event      string `json:"event"`
	ObservedAt int64  `json:"observed_at"`
}

func (o CheckWorkflowOrigin) Valid() bool {
	return o.WorkflowID > 0 && o.RunID > 0 && o.RunNumber > 0 && o.Attempt > 0 && o.SuiteID > 0 && o.CheckID > 0 && o.JobID > 0 && o.ObservedAt > 0 && EligibleCheckWorkflowEvent(o.Event)
}

func EligibleCheckWorkflowEvent(event string) bool {
	return slices.Contains([]string{"push", "pull_request", "pull_request_review", "pull_request_target", "deployment", "deployment_status"}, event)
}
