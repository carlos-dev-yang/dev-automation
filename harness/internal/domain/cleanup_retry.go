package domain

import "strings"

type CleanupRetryCommand struct {
	CommandID                   string `json:"command_id"`
	ExpectedFinalizationVersion int64  `json:"expected_finalization_version"`
	Reason                      string `json:"reason"`
}

func (c CleanupRetryCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || c.ExpectedFinalizationVersion <= 0 || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	return nil
}

type CleanupEffectGrant struct {
	EffectID         EffectID `json:"effect_id"`
	SpentTries       int      `json:"spent_tries"`
	PreviousLimit    int      `json:"previous_limit"`
	NewLimit         int      `json:"new_limit"`
	PreviousDeadline int64    `json:"previous_deadline"`
	NewDeadline      int64    `json:"new_deadline"`
}
type CleanupRetryRecord struct {
	RunID               RunID                `json:"run_id"`
	Command             CleanupRetryCommand  `json:"command"`
	Actor               string               `json:"actor"`
	EffectID            EffectID             `json:"effect_id"`
	FinalizationVersion int64                `json:"finalization_version"`
	ParentDeadline      int64                `json:"parent_deadline"`
	Grants              []CleanupEffectGrant `json:"grants"`
	CreatedAt           int64                `json:"created_at"`
}

func (e Effect) CleanupAttemptLimit() int {
	if e.CleanupTryLimit == 0 {
		return 2
	}
	return e.CleanupTryLimit
}
