package domain

type CheckExecution struct {
	Resource      Resource
	PartialHandle ExecutionHandle
	OperationKey  string
	CWD           string
	Spec          CheckSpec
	Target        Target
}
