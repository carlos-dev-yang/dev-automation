package workflow_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

func TestDevelopmentRecoveryRepairsOnlyExecutedAffectedScopeAndKeepsFutureWork(t *testing.T) {
	b, boundary := developmentBlueprint()
	b.CheckpointGroups[0].RecoveryScope = []string{"b"}
	w := expansionSettings(boundary)
	recovery, err := workflow.ExpandDevelopmentRecovery(b, boundary, w, "checkpoint:area")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recovery.Roots, []string{"b"}) || !slices.Equal(recovery.AffectedSlices, []string{"b", "c"}) || !slices.Equal(recovery.RepairSlices, []string{"b"}) || !slices.Equal(recovery.PreservedSlices, []string{"a"}) || recovery.MaxAttempts != 1 {
		t.Fatal("recovery lost bounded history scope", recovery)
	}
	names := []string{}
	for _, u := range recovery.Units {
		names = append(names, u.Step.Name)
	}
	if !slices.Equal(names, []string{"recovery:checkpoint:area", "checkpoint:area", "slice:c", "slice:d", "final"}) {
		t.Fatal("unrelated past work replayed or future work skipped", names)
	}
	repair := recovery.Units[0]
	if !slices.Equal(repair.Paths, []string{"b.go"}) || !slices.Contains(repair.Step.Requirements, "VR-2") || slices.Contains(repair.Step.Requirements, "VR-3") || repair.Step.Kind != domain.StepWork || !repair.Step.Mutable || repair.Step.Role != "worker" || len(repair.Step.RequiredRoles) != 0 || len(repair.Step.Checks) != 1 || repair.Step.Checks[0].ID != "fast" {
		t.Fatal("repair became full workflow or expanded to future slice", repair)
	}
	units, err := workflow.ExpandDevelopment(b, boundary, w)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(recovery.Units[1:], units[2:]) {
		t.Fatal("checkpoint/future/final contract changed", recovery.Units)
	}
	slices.Reverse(b.Slices)
	again, err := workflow.ExpandDevelopmentRecovery(b, boundary, w, "checkpoint:area")
	if err != nil || !reflect.DeepEqual(recovery, again) {
		t.Fatal("storage order changed repair", again, err)
	}
}

func TestDevelopmentRecoveryRechecksCompletedCheckpointsWithoutReplayWorkers(t *testing.T) {
	b, boundary := developmentBlueprint()
	w := expansionSettings(boundary)
	// c failed after area passed. a/b and the area's verdict remain historical;
	// the new repair rechecks the checkpoint but does not allocate a/b workers.
	recovery, err := workflow.ExpandDevelopmentRecovery(b, boundary, w, "slice:c")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recovery.PreservedSlices, []string{"a", "b"}) || !slices.Equal(recovery.RepairSlices, []string{"c"}) {
		t.Fatal(recovery)
	}
	names := []string{}
	for _, u := range recovery.Units {
		names = append(names, u.Step.Name)
	}
	if !slices.Equal(names, []string{"recovery:slice:c", "checkpoint:area", "slice:d", "final"}) {
		t.Fatal(names)
	}
	// Repairing review-only work must not invent a fast/full test or local A/B.
	b.AcceptanceRequirements[2].EvidenceKind = "review"
	b.Slices[2].FastChecks = []string{}
	b.Slices[2].DoneConditions[0].Checks = []string{}
	deferred, err := workflow.ExpandDevelopmentRecovery(b, boundary, w, "slice:c")
	if err != nil || !deferred.Units[0].Step.ReviewDeferred || len(deferred.Units[0].Step.Checks) != 0 || len(deferred.Units[0].Step.RequiredRoles) != 0 {
		t.Fatal("review-only repair forced expensive validation", deferred, err)
	}
	final, err := workflow.ExpandDevelopmentRecovery(b, boundary, w, "final")
	if err != nil {
		t.Fatal(err)
	}
	if len(final.RepairSlices) != 4 || len(final.PreservedSlices) != 0 || len(final.Units) != 3 || final.Units[1].Step.Name != "checkpoint:area" || final.Units[2].Step.Name != "final" || !slices.Equal(final.Units[2].Step.RequiredRoles, []string{"a", "b"}) {
		t.Fatal("final failure lost conservative integrated review", final)
	}
	for _, name := range []string{"gate0", "checkpoint:missing", "recovery:slice:c"} {
		if _, err := workflow.ExpandDevelopmentRecovery(b, boundary, w, name); err == nil {
			t.Fatal("unknown boundary granted repair", name)
		}
	}
	b.RecoveryAttempts = 0
	if _, err := workflow.ExpandDevelopmentRecovery(b, boundary, w, "slice:c"); !errors.Is(err, domain.ErrUnsupported) {
		t.Fatal("zero recovery grant created work", err)
	}
}

func TestRepeatedRecoveryKeepsExecutedLaterSlicesWhenEarlierCheckpointFails(t *testing.T) {
	b, boundary := developmentBlueprint()
	b.CheckpointGroups[0].RecoveryScope = []string{"b"}
	w := expansionSettings(boundary)
	recovery, err := workflow.ExpandDevelopmentRecoveryThrough(b, boundary, w, "checkpoint:area", "final")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recovery.RepairSlices, []string{"b", "c"}) || !slices.Equal(recovery.PreservedSlices, []string{"a", "d"}) {
		t.Fatal("lost previously executed suffix", recovery)
	}
	names := []string{}
	for _, unit := range recovery.Units {
		names = append(names, unit.Step.Name)
	}
	if !slices.Equal(names, []string{"recovery:checkpoint:area", "checkpoint:area", "final"}) {
		t.Fatal("executed suffix reissued as new work", names)
	}
	if _, err := workflow.ExpandDevelopmentRecoveryThrough(b, boundary, w, "final", "checkpoint:area"); err == nil {
		t.Fatal("frontier before failed boundary accepted")
	}
}
