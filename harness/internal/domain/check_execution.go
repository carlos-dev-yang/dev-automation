package domain

type CheckExecution struct {
	Blueprint     *BlueprintCheckInput
	AdvisoryID    EffectID
	BatchID       string
	Resource      Resource
	PartialHandle ExecutionHandle
	OperationKey  string
	CWD           string
	Spec          CheckSpec
	Target        Target
}
