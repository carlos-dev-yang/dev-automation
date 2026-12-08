package domain

import "strings"

// ReobserveCommand permits one bounded observation of an existing uncertain
// post-validation action. It never grants another push/ref update.
type ReobserveCommand struct {
	CommandID          string `json:"command_id"`
	ExpectedRunVersion int64  `json:"expected_run_version"`
	Reason             string `json:"reason"`
}

func (c ReobserveCommand) Valid() bool {
	return strings.TrimSpace(c.CommandID) != "" && len(c.CommandID) <= 256 && c.ExpectedRunVersion > 0 && strings.TrimSpace(c.Reason) != "" && len(c.Reason) <= 4096
}

type ReobservationGrant struct {
	RunID     RunID            `json:"run_id"`
	EffectID  EffectID         `json:"effect_id"`
	Actor     string           `json:"actor"`
	Kind      string           `json:"kind"`
	Command   ReobserveCommand `json:"command"`
	CreatedAt int64            `json:"created_at"`
}

func ValidObservationKind(kind string) bool {
	return kind == "merge_pr" || kind == "publish_acceptance" || kind == "git_sync" || kind == "local_integrate" || kind == "create_pr"
}
