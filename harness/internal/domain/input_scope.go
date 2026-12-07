package domain

// InputScope is a read snapshot for preparing input outside the execution-claim
// transaction. Versions and reservation identity are rechecked before allocation.
type InputScope struct {
	Source        *SourceBinding
	Run           Run
	Step          Step
	Plan          Plan
	Workspace     Workspace
	Generation    int64
	Batch         *EvaluationBatch
	Role, Purpose string
	Previous      *Attempt
	Receipt       *Receipt
	Decision      *Decision
}

func (a InputScope) SameAuthority(b InputScope) bool {
	if !a.Source.Equal(b.Source) || a.Run.ID != b.Run.ID || a.Run.Version != b.Run.Version || a.Step.ID != b.Step.ID || a.Step.Version != b.Step.Version || a.Run.PlanRevision != b.Run.PlanRevision || a.Workspace != b.Workspace || a.Generation != b.Generation || a.Role != b.Role || a.Purpose != b.Purpose {
		return false
	}
	if a.Batch == nil || b.Batch == nil {
		return a.Batch == nil && b.Batch == nil
	}
	return a.Batch.ID == b.Batch.ID && a.Batch.Version == b.Batch.Version && a.Batch.Target.Equal(b.Batch.Target)
}
