package domain

type CheckExecution struct {
	OperationKey string
	CWD          string
	Spec         CheckSpec
	Target       Target
}
