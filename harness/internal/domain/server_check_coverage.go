package domain

import (
	"cmp"
	"reflect"
	"slices"
	"strings"
)

// ServerCheckCoverage covers status checks only. Protection.OtherRules,
// reviews, actor authority and action approval are not declared satisfied.
type ServerCheckCoverage struct {
	Version      string                    `json:"version"`
	Protection   ProtectionObservation     `json:"protection"`
	TargetBefore *PRCheckTargetObservation `json:"target_before,omitempty"`
	TargetAfter  *PRCheckTargetObservation `json:"target_after,omitempty"`
	Entries      []CheckCoverageEntry      `json:"entries"`
	FailureCode  string                    `json:"failure_code,omitempty"`
}

func (s ServerCheckCoverage) ExpectedChecks(r CheckCoverageReceipt) ([]TrustedCheck, string) {
	inventory := s.Protection.RequiredChecks
	if !s.Protection.Valid() || !reflect.DeepEqual(s.Protection.Policy, r.Policy) || inventory == nil || inventory.Status != "complete" {
		return nil, "required_checks_unconfirmed"
	}
	checks := []TrustedCheck{}
	seen := map[TrustedCheck]bool{}
	if s.Version == "server-status-checks-v2" {
		for _, declared := range r.Policy.Command.Definition.RequiredChecks {
			checks = append(checks, declared)
			seen[declared] = true
		}
	}
	for _, required := range inventory.Requirements {
		check := TrustedCheck{Name: required.Name}
		if required.AppID != nil {
			check.AppID = *required.AppID
		} else {
			for _, declared := range r.Policy.Command.Definition.RequiredChecks {
				if declared.Name == check.Name {
					check.AppID = declared.AppID
				}
			}
		}
		if !check.Valid() {
			return nil, "required_source_unsupported"
		}
		if !seen[check] {
			checks = append(checks, check)
			seen[check] = true
		}
		if len(checks) > 32 {
			return nil, "required_check_limit"
		}
	}
	slices.SortFunc(checks, func(a, b TrustedCheck) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.AppID, b.AppID)) })
	return checks, ""
}

func (s ServerCheckCoverage) EntryStatus(r CheckCoverageReceipt, entry CheckCoverageEntry) string {
	if s.TargetBefore == nil || !s.targetMatches(r, s.TargetBefore) {
		return "unavailable"
	}
	r.Command.CandidateOID = s.TargetBefore.TargetOID
	status := r.EntryStatus(entry)
	if status != "success" {
		return status
	}
	for _, fact := range s.TargetBefore.Selected().Statuses {
		if strings.EqualFold(fact.Context, entry.Check.Name) {
			if fact.State == "pending" {
				return "pending"
			}
			if fact.State != "success" {
				return "unsatisfied"
			}
		}
	}
	return "success"
}

func (s ServerCheckCoverage) targetMatches(r CheckCoverageReceipt, t *PRCheckTargetObservation) bool {
	return t != nil && t.Valid() && t.Request.PR.Repository == r.Link.Repository.Registration.Repository && t.Request.PR.Number == r.Link.PRNumber &&
		t.Request.HeadOID == r.Command.CandidateOID && t.Request.BaseOID == r.Command.BaseOID && t.Before.ID == r.Link.PRID &&
		t.Before.HeadRef == "codex/"+string(r.RunID) && t.Before.BaseRef == strings.TrimPrefix(r.Link.Repository.Remote.Registration.StableRef, "refs/heads/")
}

func (s ServerCheckCoverage) TargetsCurrent(r CheckCoverageReceipt) bool {
	return s.targetMatches(r, s.TargetBefore) && s.targetMatches(r, s.TargetAfter) &&
		s.TargetBefore.TargetKind == s.TargetAfter.TargetKind && s.TargetBefore.TargetOID == s.TargetAfter.TargetOID && s.TargetBefore.Before.TestMergeOID == s.TargetAfter.Before.TestMergeOID &&
		s.TargetBefore.Before.Draft == s.TargetAfter.Before.Draft && sameCommitSignals(s.TargetBefore.Head, s.TargetAfter.Head) && sameCommitSignals(s.TargetBefore.TestMerge, s.TargetAfter.TestMerge)
}

func sameCommitSignals(a, b CommitSignals) bool {
	return a.Repository == b.Repository && a.OID == b.OID && a.HasChecks == b.HasChecks && reflect.DeepEqual(a.Statuses, b.Statuses)
}

func (s ServerCheckCoverage) Valid(r CheckCoverageReceipt) bool {
	if s.Version != "server-status-checks-v1" && s.Version != "server-status-checks-v2" || !s.Protection.Valid() || !reflect.DeepEqual(s.Protection.Policy, r.Policy) || s.Protection.Owner != r.Actor || s.Entries == nil {
		return false
	}
	if s.TargetBefore != nil && !s.targetMatches(r, s.TargetBefore) || s.TargetAfter != nil && !s.targetMatches(r, s.TargetAfter) {
		return false
	}
	checks, failure := s.ExpectedChecks(r)
	if failure != "" {
		return s.FailureCode != "" && len(s.Entries) == 0
	}
	if len(s.Entries) > len(checks) || s.FailureCode == "" && (!s.TargetsCurrent(r) || len(s.Entries) != len(checks)) {
		return false
	}
	for i, entry := range s.Entries {
		if entry.Check != checks[i] || entry.Status != s.EntryStatus(r, entry) || entry.Observation != nil && !entry.Observation.Valid() {
			return false
		}
	}
	return true
}

func (s ServerCheckCoverage) Satisfied(r CheckCoverageReceipt) bool {
	if s.FailureCode != "" || !s.Valid(r) || !s.TargetsCurrent(r) {
		return false
	}
	for _, entry := range s.Entries {
		if s.EntryStatus(r, entry) != "success" {
			return false
		}
	}
	return true
}
