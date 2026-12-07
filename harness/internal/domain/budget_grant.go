package domain

import "strings"

// BudgetGrantCommand approves additional capacity for this Run only. It does not change
// trusted settings, plan content, gate reserves or execution authority.
type BudgetGrantCommand struct {
	CommandID                 string `json:"command_id"`
	ExpectedVersion           int64  `json:"expected_version"`
	AdditionalCalls           int64  `json:"additional_calls"`
	AdditionalModelTimeMillis int64  `json:"additional_model_time_millis"`
	Reason                    string `json:"reason"`
}

func (c BudgetGrantCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || c.ExpectedVersion <= 0 || c.AdditionalCalls < 0 || c.AdditionalModelTimeMillis < 0 || (c.AdditionalCalls == 0 && c.AdditionalModelTimeMillis == 0) || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	return nil
}

type BudgetGrantRecord struct {
	RunID           RunID              `json:"run_id"`
	Command         BudgetGrantCommand `json:"command"`
	Actor           string             `json:"actor"`
	PlanRevision    int64              `json:"plan_revision"`
	Version         int64              `json:"version"`
	CallsBefore     Budget             `json:"calls_before"`
	ModelTimeBefore Budget             `json:"model_time_before"`
	CallsLimit      int64              `json:"calls_limit"`
	ModelTimeLimit  int64              `json:"model_time_limit"`
	CreatedAt       int64              `json:"created_at"`
}
