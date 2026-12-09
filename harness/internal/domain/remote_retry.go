package domain

import (
	"slices"
	"strings"
)

type RemoteRetryCommand struct {
	CommandID          string   `json:"command_id"`
	Kind               string   `json:"kind"`
	PreviousEffectID   EffectID `json:"previous_effect_id"`
	ExpectedRunVersion int64    `json:"expected_run_version"`
	CandidateOID       string   `json:"candidate_oid"`
	Reason             string   `json:"reason"`
}

func (c RemoteRetryCommand) Valid() bool {
	return validEvolutionText(c.CommandID, 256) && slices.Contains([]string{"git_sync", "create_pr", "publish_acceptance", "merge_pr"}, c.Kind) && c.PreviousEffectID != "" && c.ExpectedRunVersion > 0 && validPROID(c.CandidateOID) && validEvolutionText(c.Reason, 4096)
}

type RemoteRetryReceipt struct {
	RunID     RunID              `json:"run_id"`
	Actor     string             `json:"actor"`
	Command   RemoteRetryCommand `json:"command"`
	EffectID  EffectID           `json:"effect_id"`
	Attempt   int                `json:"attempt"`
	CreatedAt int64              `json:"created_at"`
}

func ValidRemoteEffectID(id RunID, kind string, effect EffectID) bool {
	base := kind + ":" + string(id)
	if string(effect) == base {
		return true
	}
	suffix, ok := strings.CutPrefix(string(effect), base+":retry:")
	return ok && scopeName.MatchString(suffix)
}
