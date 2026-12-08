package workflow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// BlueprintBoundary is supplied by the approved Run contract, never by a
// planner's JSON. Paths are literal repository-relative filenames (no globs).
type BlueprintBoundary = domain.BlueprintBoundary
type BlueprintLayout struct{ SliceOrder []string }

func blueprintError(reason string) error {
	return fmt.Errorf("%w: blueprint %s", domain.ErrInvalidRequest, reason)
}
func blueprintText(s string) bool { return strings.TrimSpace(s) != "" && len(s) <= 4096 }
func blueprintID(s string) bool {
	return blueprintText(s) && strings.TrimSpace(s) == s && len(s) <= 128 && !strings.ContainsAny(s, "\r\n\x00")
}
func blueprintSet(items []string, required bool) bool {
	if len(items) > 256 || (required && len(items) == 0) {
		return false
	}
	seen := map[string]bool{}
	for _, item := range items {
		if !blueprintText(item) || seen[item] {
			return false
		}
		seen[item] = true
	}
	return true
}
func ParseBlueprint(raw []byte, boundary BlueprintBoundary) (domain.Blueprint, BlueprintLayout, error) {
	var b domain.Blueprint
	if err := domain.DecodeStrictBounded(raw, &b, 1<<20); err != nil {
		return b, BlueprintLayout{}, err
	}
	layout, err := ValidateBlueprint(b, boundary)
	return b, layout, err
}
func ValidateBlueprint(b domain.Blueprint, boundary BlueprintBoundary) (BlueprintLayout, error) {
	var layout BlueprintLayout
	if err := blueprintBoundary(b, boundary); err != nil {
		return layout, err
	}
	checks, err := blueprintChecks(boundary.Checks)
	if err != nil {
		return layout, err
	}
	requirements, err := blueprintRequirements(b.AcceptanceRequirements)
	if err != nil {
		return layout, err
	}
	layout.SliceOrder, err = blueprintOrder(b.Slices)
	if err != nil {
		return BlueprintLayout{}, err
	}
	covered := map[string]bool{}
	for _, slice := range b.Slices {
		if err := validateBlueprintSlice(slice, boundary.Paths, requirements, checks, covered); err != nil {
			return BlueprintLayout{}, err
		}
	}
	if !blueprintSet(b.FinalReviewScope, true) || len(b.FinalReviewScope) != len(requirements) {
		return BlueprintLayout{}, blueprintError("final coverage")
	}
	for _, vr := range b.FinalReviewScope {
		if _, ok := requirements[vr]; !ok || !covered[vr] {
			return BlueprintLayout{}, blueprintError("uncovered requirement")
		}
	}
	if !blueprintCheckRefs(b.FullChecks, checks, true) {
		return BlueprintLayout{}, blueprintError("full checks")
	}
	required := false
	for _, id := range b.FullChecks {
		required = required || checks[id].Required
	}
	if !required {
		return BlueprintLayout{}, blueprintError("missing required full check")
	}
	if err := blueprintCheckpoints(b, layout, checks); err != nil {
		return BlueprintLayout{}, err
	}
	return layout, nil
}
func blueprintChecks(specs []domain.CheckSpec) (map[string]domain.CheckSpec, error) {
	checks := map[string]domain.CheckSpec{}
	if len(specs) > 256 {
		return nil, blueprintError("check limit")
	}
	for _, spec := range specs {
		if _, exists := checks[spec.ID]; exists || !spec.Valid() {
			return nil, blueprintError("approved checks")
		}
		checks[spec.ID] = spec
	}
	return checks, nil
}
func blueprintRequirements(items []domain.BlueprintRequirement) (map[string]domain.BlueprintRequirement, error) {
	result := map[string]domain.BlueprintRequirement{}
	if len(items) == 0 || len(items) > 256 {
		return nil, blueprintError("requirements")
	}
	for _, r := range items {
		if _, exists := result[r.ID]; exists || !blueprintID(r.ID) || !blueprintText(r.Expectation) || !slices.Contains([]string{"check", "review"}, r.EvidenceKind) {
			return nil, blueprintError("requirement definition")
		}
		result[r.ID] = r
	}
	return result, nil
}
func blueprintCheckRefs(ids []string, checks map[string]domain.CheckSpec, required bool) bool {
	if !blueprintSet(ids, required) {
		return false
	}
	for _, id := range ids {
		if _, ok := checks[id]; !ok {
			return false
		}
	}
	return true
}
func validateBlueprintSlice(s domain.BlueprintSlice, paths []string, requirements map[string]domain.BlueprintRequirement, checks map[string]domain.CheckSpec, covered map[string]bool) error {
	if !blueprintText(s.Goal) || !blueprintSet(s.Paths, true) || !domain.ChangesWithinScope(s.Paths, paths) {
		return blueprintError("slice scope/goal: " + s.ID)
	}
	if !blueprintSet(s.VRIDs, true) || !blueprintCheckRefs(s.FastChecks, checks, false) || len(s.DoneConditions) == 0 || len(s.DoneConditions) > 256 {
		return blueprintError("slice coverage/checks: " + s.ID)
	}
	conditions := map[string]bool{}
	for _, condition := range s.DoneConditions {
		r, ok := requirements[condition.VRID]
		if !ok || !slices.Contains(s.VRIDs, condition.VRID) || !blueprintText(condition.Expectation) || !blueprintCheckRefs(condition.Checks, checks, r.EvidenceKind == "check") {
			return blueprintError("condition evidence: " + s.ID)
		}
		for _, id := range condition.Checks {
			if !slices.Contains(s.FastChecks, id) || !checks[id].Required {
				return blueprintError("condition requires a mandatory fast check: " + s.ID)
			}
		}
		conditions[condition.VRID] = true
	}
	for _, vr := range s.VRIDs {
		if !conditions[vr] {
			return blueprintError("missing condition: " + s.ID)
		}
		covered[vr] = true
	}
	return nil
}
func blueprintCheckpoints(b domain.Blueprint, layout BlueprintLayout, checks map[string]domain.CheckSpec) error {
	if len(b.CheckpointGroups) > len(b.Slices) {
		return blueprintError("checkpoint limit")
	}
	positions := map[string]int{}
	for i, id := range layout.SliceOrder {
		positions[id] = i
	}
	groups := map[string]bool{}
	endpoints := map[string]string{}
	for _, s := range b.Slices {
		if s.CheckpointAfter == "" {
			continue
		}
		if _, exists := endpoints[s.CheckpointAfter]; exists {
			return blueprintError("duplicate checkpoint endpoint")
		}
		endpoints[s.CheckpointAfter] = s.ID
	}
	for _, g := range b.CheckpointGroups {
		if !blueprintID(g.ID) || groups[g.ID] || !blueprintSet(g.SliceIDs, true) || !blueprintSet(g.RecoveryScope, true) || !blueprintCheckRefs(g.Checks, checks, true) || !hasRequiredBlueprintCheck(g.Checks, checks) {
			return blueprintError("checkpoint definition")
		}
		last := ""
		for _, id := range g.SliceIDs {
			if _, exists := positions[id]; !exists {
				return blueprintError("checkpoint slice")
			}
			if last == "" || positions[id] > positions[last] {
				last = id
			}
		}
		if endpoints[g.ID] != last {
			return blueprintError("checkpoint before group completion")
		}
		for _, id := range g.RecoveryScope {
			if !slices.Contains(g.SliceIDs, id) {
				return blueprintError("checkpoint recovery scope")
			}
		}
		groups[g.ID] = true
	}
	for id := range endpoints {
		if !groups[id] {
			return blueprintError("unknown checkpoint endpoint")
		}
	}
	return nil
}

func blueprintBoundary(b domain.Blueprint, boundary BlueprintBoundary) error {
	if b.SchemaVersion != "blueprint-v1" || b.RunID == "" || b.RunID != boundary.RunID || b.PlanRevision <= 0 || b.PlanRevision != boundary.PlanRevision {
		return blueprintError("identity/revision")
	}
	if !blueprintSet(b.Goals, true) || !blueprintSet(b.NonGoals, false) || len(b.UnresolvedDecisions) != 0 {
		return blueprintError("goals or unresolved decisions")
	}
	if boundary.MaxRecoveryAttempts < 0 || b.RecoveryAttempts < 0 || b.RecoveryAttempts > boundary.MaxRecoveryAttempts {
		return blueprintError("recovery budget")
	}
	if !blueprintSet(boundary.Paths, true) || !domain.ChangesWithinScope(boundary.Paths, boundary.Paths) {
		return blueprintError("approved paths")
	}
	return nil
}

func hasRequiredBlueprintCheck(ids []string, checks map[string]domain.CheckSpec) bool {
	for _, id := range ids {
		if checks[id].Required {
			return true
		}
	}
	return false
}
