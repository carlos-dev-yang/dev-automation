package domain

type CheckExecution struct {
	BatchID       string
	Resource      Resource
	PartialHandle ExecutionHandle
	OperationKey  string
	CWD           string
	Spec          CheckSpec
	Target        Target
}
