package domain

type AttemptStatus string

const (
	AttemptAllocated  AttemptStatus = "allocated"
	AttemptStarting   AttemptStatus = "starting"
	AttemptRunning    AttemptStatus = "running"
	AttemptStopping   AttemptStatus = "stopping"
	AttemptCollecting AttemptStatus = "collecting"
	AttemptExited     AttemptStatus = "exited"
	AttemptFailed     AttemptStatus = "failed"
	AttemptCancelled  AttemptStatus = "cancelled"
	AttemptUnknown    AttemptStatus = "unknown"
)

type ExecutionFacts struct{ Started, NotStarted, Alive, Stopped, Collected, CleanupComplete bool }

func CheckAttemptTransition(from, to AttemptStatus, f ExecutionFacts) error {
	allowed := false
	switch to {
	case AttemptStarting:
		allowed = from == AttemptAllocated
	case AttemptRunning:
		allowed = from == AttemptStarting && f.Started
	case AttemptStopping:
		allowed = from == AttemptRunning || (from == AttemptUnknown && f.Alive)
	case AttemptUnknown:
		allowed = from == AttemptStarting || from == AttemptRunning || from == AttemptStopping
	case AttemptCollecting:
		allowed = ((from == AttemptRunning || from == AttemptStopping || from == AttemptUnknown) && f.Stopped) || ((from == AttemptStarting || from == AttemptAllocated) && f.NotStarted)
	case AttemptExited, AttemptFailed, AttemptCancelled:
		allowed = from == AttemptCollecting && f.Collected && f.CleanupComplete && (f.Stopped || f.NotStarted)
	}
	if !allowed {
		return invalid(from, to)
	}
	return nil
}

type CompletionGoal string

const (
	GoalAnswer    CompletionGoal = "answer"
	GoalValidated CompletionGoal = "validated"
	GoalSynced    CompletionGoal = "synced"
	GoalPRReady   CompletionGoal = "pr_ready"
	GoalMerged    CompletionGoal = "merged"
)

func (g CompletionGoal) Valid() bool {
	return g == GoalAnswer || g == GoalValidated || g == GoalSynced || g == GoalPRReady || g == GoalMerged
}

type CompletionFacts struct{ AnswerReady, FinalAccepted, RequiredEvidenceReady, ExecutionQuiescent, Synced, PRReady, IntegrationConfirmed bool }

func GoalSatisfied(goal CompletionGoal, f CompletionFacts) bool {
	if !f.RequiredEvidenceReady || !f.ExecutionQuiescent {
		return false
	}
	if goal == GoalAnswer {
		return f.AnswerReady
	}
	if !f.FinalAccepted {
		return false
	}
	switch goal {
	case GoalValidated:
		return true
	case GoalSynced:
		return f.Synced
	case GoalPRReady:
		return f.Synced && f.PRReady
	case GoalMerged:
		return f.IntegrationConfirmed
	default:
		return false
	}
}
