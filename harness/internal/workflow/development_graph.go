package workflow

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"slices"
)

// Lexical ID ordering of ready slices is stable across JSON/SQL storage order.
// This is a sequential schedule, not a parallel DAG executor.
func blueprintOrder(items []domain.BlueprintSlice) ([]string, error) {
	if len(items) == 0 || len(items) > 128 {
		return nil, blueprintError("slice limit")
	}
	byID := map[string]domain.BlueprintSlice{}
	ids := make([]string, 0, len(items))
	for _, s := range items {
		if _, exists := byID[s.ID]; exists || !blueprintID(s.ID) || !blueprintSet(s.DependsOn, false) {
			return nil, blueprintError("slice identity/dependencies")
		}
		byID[s.ID] = s
		ids = append(ids, s.ID)
	}
	for _, s := range items {
		for _, dep := range s.DependsOn {
			if _, exists := byID[dep]; !exists || dep == s.ID {
				return nil, blueprintError("unknown/self dependency")
			}
		}
	}
	slices.Sort(ids)
	order := make([]string, 0, len(items))
	done := map[string]bool{}
	for len(order) < len(ids) {
		next := ""
		for _, id := range ids {
			if !done[id] && dependenciesDone(byID[id].DependsOn, done) {
				next = id
				break
			}
		}
		if next == "" {
			return nil, blueprintError("dependency cycle")
		}
		order = append(order, next)
		done[next] = true
	}
	return order, nil
}
func dependenciesDone(ids []string, done map[string]bool) bool {
	for _, id := range ids {
		if !done[id] {
			return false
		}
	}
	return true
}

// AffectedSlices follows explicit dependencies. Sharing a path does not prove
// semantic dependency or authorize overwriting the unaffected slice's changes.
// Recovery still requires preservation checks and final integrated verification.
func AffectedSlices(b domain.Blueprint, roots []string) ([]string, error) {
	order, err := blueprintOrder(b.Slices)
	if err != nil {
		return nil, err
	}
	if !blueprintSet(roots, true) {
		return nil, blueprintError("recovery roots")
	}
	affected := map[string]bool{}
	byID := map[string]domain.BlueprintSlice{}
	for _, s := range b.Slices {
		byID[s.ID] = s
	}
	for _, id := range roots {
		if _, exists := byID[id]; !exists {
			return nil, blueprintError("unknown recovery root")
		}
		affected[id] = true
	}
	result := []string{}
	for _, id := range order {
		for _, dep := range byID[id].DependsOn {
			if affected[dep] {
				affected[id] = true
			}
		}
		if affected[id] {
			result = append(result, id)
		}
	}
	return result, nil
}
