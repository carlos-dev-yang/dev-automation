package domain

import (
	"fmt"
	"slices"
)

type RunStatus string

const (
	RunIntake    RunStatus = "intake"
	RunPlanning  RunStatus = "planning"
	RunActive    RunStatus = "active"
	RunWaiting   RunStatus = "waiting"
	RunStopping  RunStatus = "stopping"
	RunDone      RunStatus = "done"
	RunFailed    RunStatus = "failed"
	RunCancelled RunStatus = "cancelled"
)

func (s RunStatus) Terminal() bool { return s == RunDone || s == RunFailed || s == RunCancelled }

type StepKind string

const (
	StepWork StepKind = "work"
	StepPlan StepKind = "plan"
	StepGate StepKind = "gate"
)

type StepStatus string

const (
	StepPending     StepStatus = "pending"
	StepReady       StepStatus = "ready"
	StepRunning     StepStatus = "running"
	StepSubmitting  StepStatus = "submitting"
	StepVerifying   StepStatus = "verifying"
	StepBlocked     StepStatus = "blocked"
	StepAccepted    StepStatus = "accepted"
	StepRejected    StepStatus = "rejected"
	StepErrored     StepStatus = "errored"
	StepCancelled   StepStatus = "cancelled"
	StepInvalidated StepStatus = "invalidated"
)

type TransitionFacts struct {
	RecheckExistingCandidate                                               bool
	CollectionRecovered                                                    bool
	CancelRequested, PlanReady, DependenciesReady, ExecutionAuthorized     bool
	ExecutionStopped, ExecutionCleanupComplete, EvidenceReady, TargetValid bool
	CycleRecorded, ReservationHeld, WorkspaceRequired, GoalSatisfied       bool
	FinalizationEligible, VerdictValid, WaitResolved, ReplanAuthorized     bool
	FinalizationsAllocated                                                 int
	WaitReason                                                             string
}

func (f TransitionFacts) quiescent() bool { return f.ExecutionStopped && f.ExecutionCleanupComplete }
func (f TransitionFacts) verificationReady() bool {
	return f.quiescent() && f.EvidenceReady && f.TargetValid && f.CycleRecorded && (!f.WorkspaceRequired || f.ReservationHeld)
}
func invalid(from, to any) error { return fmt.Errorf("%w: %v -> %v", ErrInvalidTransition, from, to) }
func CheckRunTransition(from, to RunStatus, f TransitionFacts) error {
	if from.Terminal() {
		return invalid(from, to)
	}
	if f.CancelRequested && !slices.Contains([]RunStatus{RunStopping, RunCancelled}, to) {
		return invalid(from, to)
	}
	allowed := false
	switch to {
	case RunPlanning:
		allowed = from == RunIntake || canReplan(from, f)
	case RunActive:
		allowed = (from == RunPlanning && f.PlanReady) || (from == RunWaiting && f.WaitResolved && f.PlanReady && f.quiescent())
	case RunWaiting:
		allowed = slices.Contains([]RunStatus{RunActive, RunPlanning}, from) && ValidWaitReason(f.WaitReason)
	case RunStopping:
		allowed = slices.Contains([]RunStatus{RunPlanning, RunActive, RunWaiting, RunIntake}, from)
	case RunCancelled:
		allowed = from == RunStopping && f.quiescent() && f.EvidenceReady
	case RunDone:
		allowed = from == RunActive && f.GoalSatisfied && f.EvidenceReady && f.quiescent()
	case RunFailed:
		allowed = slices.Contains([]RunStatus{RunActive, RunPlanning, RunWaiting}, from) && f.quiescent() && f.EvidenceReady
	}
	if !allowed {
		return invalid(from, to)
	}
	return nil
}
func ValidWaitReason(s string) bool {
	switch s {
	case "decision", "recovery", "recovery_limit", "approval", "budget", "skill_review", "provider_quota", "process_unknown", "cleanup_required", "evidence_unavailable", "sync_failed", "sync_approval", "remote_integration", "unsupported_workflow", "integration_required":
		return true
	default:
		return false
	}
}
func CheckStepTransition(kind StepKind, from, to StepStatus, f TransitionFacts) error {
	if !slices.Contains([]StepKind{StepWork, StepPlan, StepGate}, kind) {
		return invalid(from, to)
	}
	if f.CancelRequested && to != StepCancelled && to != StepBlocked {
		return invalid(from, to)
	}
	allowed := false
	switch to {
	case StepReady:
		allowed = readyTransition(from, f)
	case StepRunning:
		allowed = kind != StepGate && from == StepReady && f.ExecutionAuthorized
	case StepSubmitting:
		allowed = submissionSource(kind, from, f)
	case StepVerifying:
		allowed = canVerify(kind, from, f)
	case StepBlocked:
		allowed = slices.Contains([]StepStatus{StepRunning, StepSubmitting, StepVerifying}, from) && ValidWaitReason(f.WaitReason)
	case StepAccepted, StepRejected, StepErrored:
		allowed = from == StepVerifying && f.VerdictValid && f.verificationReady()
	case StepCancelled:
		allowed = from != StepAccepted && from != StepCancelled && f.CancelRequested && f.quiescent()
	case StepInvalidated:
		allowed = f.ReplanAuthorized && f.quiescent() && from != StepCancelled
	case StepPending:
		allowed = from == StepInvalidated && f.ReplanAuthorized
	}
	if !allowed {
		return invalid(from, to)
	}
	return nil
}
func readyTransition(from StepStatus, f TransitionFacts) bool {
	switch from {
	case StepPending:
		return f.PlanReady && f.DependenciesReady
	case StepSubmitting:
		return f.FinalizationEligible && f.FinalizationsAllocated == 0 && f.quiescent() && f.ReservationHeld
	case StepBlocked, StepRejected, StepErrored:
		return f.WaitResolved && f.quiescent() && f.PlanReady
	default:
		return false
	}
}

func verificationSource(kind StepKind, from StepStatus) bool {
	return slices.Contains([]StepStatus{StepSubmitting, StepBlocked}, from) || (kind == StepGate && from == StepReady)
}

func canReplan(from RunStatus, f TransitionFacts) bool {
	return (from == RunActive || (from == RunWaiting && f.WaitResolved)) && f.ReplanAuthorized && f.quiescent()
}
func canVerify(kind StepKind, from StepStatus, f TransitionFacts) bool {
	return verificationSource(kind, from) && f.verificationReady() && (from != StepReady || f.ExecutionAuthorized)
}

func submissionSource(kind StepKind, from StepStatus, f TransitionFacts) bool {
	if kind == StepWork && from == StepErrored {
		return f.RecheckExistingCandidate && f.WaitResolved && f.PlanReady && f.ReservationHeld && f.quiescent()
	}
	return kind != StepGate && (from == StepRunning || (from == StepBlocked && f.CollectionRecovered && f.quiescent()))
}
