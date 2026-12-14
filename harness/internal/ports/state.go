package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type StateStore interface {
	RunEffects(context.Context, domain.RunID) ([]domain.Effect, error)
	ReadProject(context.Context, string) (domain.Project, error)
	ReadActivation(context.Context, string, string) (domain.Activation, error)
	ActivationEvents(context.Context, string, string) ([]domain.Activation, error)
	ReadResource(context.Context, string) (domain.Resource, error)
	Resources(context.Context, domain.RunID) ([]domain.Resource, error)
	ReadFinalization(context.Context, domain.RunID) (domain.Finalization, error)
	ReadBatch(context.Context, string) (domain.EvaluationBatch, error)
	ReadCandidate(context.Context, domain.StepID) (domain.Candidate, error)
	Transact(context.Context, func(StateTx) error) error
	ReadRun(context.Context, domain.RunID) (domain.Run, error)
	Events(context.Context, domain.RunID, int64) ([]domain.Event, error)
	FindActionCandidates(context.Context, int) ([]domain.StepID, error)
	ReadWorkspace(context.Context, domain.WorkspaceID) (domain.Workspace, error)
	ReadBudget(context.Context, domain.RunID) (domain.Budget, error)
	PendingEffects(context.Context, int) ([]domain.Effect, error)
	Attempts(context.Context, domain.RunID) ([]domain.Attempt, error)
	PendingDecision(context.Context, domain.RunID) (domain.Decision, error)
}
type StateTx interface {
	ReadChat(context.Context, string) (domain.ChatTurn, error)
	RecordHostTiming(context.Context, string, domain.CallTimeline) error
	WriteChat(context.Context, domain.ChatTurn, int64) error
	ReadRemoteActionEffect(context.Context, domain.RunID, string) (domain.Effect, error)
	RemoteRetries(context.Context, domain.RunID) ([]domain.RemoteRetryReceipt, error)
	InsertRemoteRetry(context.Context, domain.RemoteRetryReceipt) error
	FindPlanningRetry(context.Context, domain.RunID, string) (domain.PlanRecord, error)
	CountPlanningRetries(context.Context, domain.RunID) (int, error)
	InsertPlanningRetry(context.Context, domain.RunID, string, int64) error
	ReadPublicationApplication(context.Context, string, string, string) (string, error)
	InsertPublicationApplication(context.Context, string, string, string, string) error
	ReplaceRunSources(context.Context, domain.RunID, int64, []domain.TrustSourceRef) error
	ReadPublication(context.Context, string) (domain.Publication, error)
	FindPublication(context.Context, domain.RunID, string) (domain.Publication, error)
	InsertPublication(context.Context, domain.Publication) error
	ReadReplayResult(context.Context, string) (domain.ReplayResult, error)
	InsertReplayResult(context.Context, domain.ReplayResult) error
	FindReplayExecution(context.Context, string, string) (domain.ReplayExecution, error)
	ReadReplayExecution(context.Context, string) (domain.ReplayExecution, error)
	InsertReplayExecution(context.Context, domain.ReplayExecution) error
	RunEventPage(context.Context, domain.RunID, int64) (domain.RunEventPage, error)
	ChannelState
	CheckCoverageState
	ProtectionObservationState
	IntegrationPolicyState
	ReadPRRepository(context.Context, string, string) (domain.PRRepositoryRecord, error)
	InsertPRRepository(context.Context, domain.PRRepositoryRecord) error
	ReadPRLink(context.Context, domain.RunID) (domain.PRLink, error)
	InsertPRLink(context.Context, domain.PRLink) error
	ReadPRObservation(context.Context, domain.RunID, string) (domain.PRObservationReceipt, error)
	InsertPRObservation(context.Context, domain.PRObservationReceipt) (int64, error)
	PRObservationPage(context.Context, domain.RunID, int64) ([]domain.PRObservationReceipt, error)
	BudgetChildren(context.Context, domain.RunID) ([]domain.RunID, error)
	FindReplayPlan(context.Context, string, string) (domain.ReplayPlan, error)
	ReadReplayPlan(context.Context, string) (domain.ReplayPlan, error)
	InsertReplayPlan(context.Context, domain.ReplayPlan) error
	FindEvolutionCase(context.Context, string, string) (domain.EvolutionCase, error)
	ReadEvolutionCase(context.Context, string) (domain.EvolutionCase, error)
	InsertEvolutionCase(context.Context, domain.EvolutionCase) error
	RelatedCasePage(context.Context, string, string, string) (domain.CasePage, error)
	FindEvolutionFinding(context.Context, string, string) (domain.EvolutionFinding, error)
	ReadEvolutionFinding(context.Context, string) (domain.EvolutionFinding, error)
	BlockingSkillFinding(context.Context, domain.RunID) (domain.EvolutionFinding, error)
	InsertEvolutionFinding(context.Context, domain.EvolutionFinding) error
	CASEvolutionFinding(context.Context, domain.EvolutionFinding, int64) error
	ReadFindingReview(context.Context, string, string) (domain.FindingReview, error)
	FindingReviewPage(context.Context, string, int64) ([]domain.FindingReview, error)
	InsertFindingReview(context.Context, domain.FindingReview) error
	FindImprovementProposal(context.Context, string, string) (domain.ImprovementProposal, error)
	ReadImprovementProposal(context.Context, string) (domain.ImprovementProposal, error)
	InsertImprovementProposal(context.Context, domain.ImprovementProposal) error
	ReadReobservationGrant(context.Context, domain.RunID, string, string) (domain.ReobservationGrant, error)
	ReadSyncRemote(context.Context, string, string) (domain.SyncRemote, error)
	InsertSyncRemote(context.Context, domain.SyncRemote) error
	ReadPreparationBlock(context.Context, domain.RunID, string, string) (domain.PreparationBlock, error)
	FindDevelopmentActivation(context.Context, domain.RunID, string) (domain.DevelopmentActivation, error)
	InsertDevelopmentActivation(context.Context, domain.DevelopmentActivation) error
	FindCleanupRetry(context.Context, domain.RunID, string) (domain.CleanupRetryRecord, error)
	InsertCleanupRetry(context.Context, domain.CleanupRetryRecord) error
	EffectsForRun(context.Context, domain.RunID) ([]domain.Effect, error)
	FindFeedback(context.Context, string, string, string) (domain.FeedbackRecord, error)
	ReadFeedback(context.Context, string) (domain.FeedbackRecord, error)
	InsertFeedback(context.Context, string, domain.FeedbackRecord) error
	MarkFeedbackTriaged(context.Context, string) error
	ReclaimUnissuedStableReservation(context.Context, domain.WorkspaceID, domain.RunID, int64) error
	ReadBudgetWait(context.Context, domain.RunID) (domain.BudgetWait, error)
	PutBudgetWait(context.Context, domain.BudgetWait) error
	DeleteBudgetWait(context.Context, domain.RunID) error
	FindBudgetGrant(context.Context, domain.RunID, string) (domain.BudgetGrantRecord, error)
	InsertBudgetGrant(context.Context, domain.BudgetGrantRecord) error
	BudgetGrants(context.Context, domain.RunID) ([]domain.BudgetGrantRecord, error)
	FindAttemptByTokenHash(context.Context, string) (domain.Attempt, error)
	ReadProject(context.Context, string) (domain.Project, error)
	InsertProject(context.Context, domain.Project) error
	ReadActivation(context.Context, string, string) (domain.Activation, error)
	CheckpointEvent(context.Context, domain.RunID, string) (string, error)
	DeliveryHistory(context.Context, domain.AttemptID) ([]domain.Delivery, error)
	ActivationScopes(context.Context) ([]string, error)
	SaveActivation(context.Context, domain.Activation, int64) error
	ActiveSources(context.Context, string) ([]domain.TrustSourceRef, error)
	InsertResource(context.Context, domain.Resource) error
	ReadResource(context.Context, string) (domain.Resource, error)
	ResourceForEffect(context.Context, domain.EffectID) (domain.Resource, error)
	CASResource(context.Context, domain.Resource, int64) error
	CASStableView(context.Context, domain.Resource, int64) error
	ReserveStablePreparation(context.Context, domain.WorkspaceID, domain.EffectID, int64) error
	CompleteStablePreparation(context.Context, domain.WorkspaceID, domain.EffectID, domain.RunID, int64) error
	ReleaseStableReservations(context.Context, domain.RunID) error
	CompleteWorkspacePreparation(context.Context, domain.WorkspaceID, domain.EffectID) error
	RetireWorkspace(context.Context, domain.WorkspaceID, domain.RunID, domain.EffectID, int64) error
	MarkWorkspaceRemoved(context.Context, domain.WorkspaceID, domain.EffectID, int64) error
	ReadEffectByKey(context.Context, string) (domain.Effect, error)
	WriteManagedEffect(context.Context, domain.Effect, string) error
	FindStartEffect(context.Context, domain.AttemptID) (domain.Effect, error)
	ReadFinalization(context.Context, domain.RunID) (domain.Finalization, error)
	InsertFinalization(context.Context, domain.Finalization) error
	CASFinalization(context.Context, domain.Finalization, int64) error
	ReadCleanupPolicy(context.Context, domain.RunID) (string, error)
	ReadSteps(context.Context, domain.RunID, int64) ([]domain.Step, error)
	Attempts(context.Context, domain.RunID) ([]domain.Attempt, error)
	HasUnsafeEffects(context.Context, domain.RunID) (bool, error)
	CancelPendingWorkEffects(context.Context, domain.RunID) error

	InsertBatch(context.Context, domain.EvaluationBatch) error
	ReadBatch(context.Context, string) (domain.EvaluationBatch, error)
	CASBatch(context.Context, domain.EvaluationBatch, int64) error
	PutArtifact(context.Context, domain.ArtifactRef) error
	ReadArtifact(context.Context, string) (domain.ArtifactRef, error)
	PutCandidate(context.Context, domain.Candidate) error
	ReadCandidate(context.Context, domain.StepID) (domain.Candidate, error)
	FindIntake(context.Context, string, string) (domain.Run, error)
	ReadRun(context.Context, domain.RunID) (domain.Run, error)
	InsertRun(context.Context, domain.Run) error
	CASRun(context.Context, domain.Run, int64) error
	AppendEvent(context.Context, domain.Event) error
	HasPendingSkillReview(context.Context, domain.RunID) (bool, error)
	InsertPlan(context.Context, domain.PlanRecord) error
	ReadPlan(context.Context, domain.RunID, int64) (domain.PlanRecord, error)
	InsertStep(context.Context, domain.Step) error
	ReadStep(context.Context, domain.StepID) (domain.Step, error)
	CASStep(context.Context, domain.Step, int64) error
	InsertWorkspace(context.Context, domain.Workspace) error
	ReadWorkspace(context.Context, domain.WorkspaceID) (domain.Workspace, error)
	ReserveWorkspace(context.Context, domain.WorkspaceID, domain.RunID, int64) error
	InsertBudget(context.Context, domain.RunID, domain.Budget) error
	ReadBudget(context.Context, domain.RunID) (domain.Budget, error)
	WriteBudget(context.Context, domain.RunID, domain.Budget) error
	ReadModelTimeBudget(context.Context, domain.RunID) (domain.Budget, error)
	WriteModelTimeBudget(context.Context, domain.RunID, domain.Budget) error
	HasActiveWriter(context.Context) (bool, error)
	InsertAttempt(context.Context, domain.Attempt) error
	RevokeRunTokens(context.Context, domain.RunID) error
	InsertEffect(context.Context, domain.Effect) error
	ReadEffect(context.Context, domain.EffectID) (domain.Effect, error)
	SetEffectState(context.Context, domain.EffectID, string, string) error
	ReadAttempt(context.Context, domain.AttemptID) (domain.Attempt, error)
	WriteAttempt(context.Context, domain.Attempt, domain.AttemptStatus) error
	SetWorkspaceReservation(context.Context, domain.WorkspaceID, domain.RunID, int64, string) error
	FindReceipt(context.Context, domain.AttemptID, string) (domain.Receipt, error)
	SubmissionForAttempt(context.Context, domain.AttemptID) (domain.Receipt, error)
	InsertReceipt(context.Context, domain.Receipt) error
	InsertDecision(context.Context, domain.Decision) error
	ReadDecision(context.Context, string) (domain.Decision, error)
	PendingDecision(context.Context, domain.RunID) (domain.Decision, error)
	DecisionForAttempt(context.Context, domain.AttemptID) (domain.Decision, error)
	AnswerDecision(context.Context, string, string) error
}

type CheckpointStore interface {
	Dispose(context.Context, domain.Resource, string, int64, []string) (domain.Checkpoint, error)
	RestoreCheckpoint(context.Context, domain.Resource, domain.Checkpoint) (string, error)
	RecoverCheckpoint(context.Context, domain.Project, domain.SyncRemote, domain.Resource, domain.Checkpoint, []string) error
	PublishCheckpoint(context.Context, domain.Project, domain.SyncRemote, domain.Resource, domain.Checkpoint, []string, bool, bool) error
	RetirePublishedRef(context.Context, domain.Resource, domain.Checkpoint) error
}
