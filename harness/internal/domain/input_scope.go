package domain

import "reflect"

// InputScope is a read snapshot for preparing input outside the execution-claim
// transaction. Versions and reservation identity are rechecked before allocation.
type InputScope struct {
	DesignFailure   *EvaluationBatch
	Corrections     []Correction
	TargetBody      *ArtifactRef
	PlanningContext *PlanningContext
	Source          *SourceBinding
	Run             Run
	Step            Step
	Plan            Plan
	Workspace       Workspace
	Generation      int64
	Batch           *EvaluationBatch
	PreviousBatch   *EvaluationBatch
	Candidate       *Candidate
	Progress        *Candidate
	Role, Purpose   string
	Previous        *Attempt
	Receipt         *Receipt
	Decision        *Decision
}

func (a InputScope) SameAuthority(b InputScope) bool {
	if !sameArtifactRef(a.TargetBody, b.TargetBody) || !a.PlanningContext.Equal(b.PlanningContext) || !a.Source.Equal(b.Source) || a.Run.ID != b.Run.ID || a.Run.Version != b.Run.Version || a.Step.ID != b.Step.ID || a.Step.Version != b.Step.Version || a.Run.PlanRevision != b.Run.PlanRevision || a.Workspace != b.Workspace || a.Generation != b.Generation || a.Role != b.Role || a.Purpose != b.Purpose {
		return false
	}
	return reflect.DeepEqual(a.Corrections, b.Corrections) && sameBatchAuthority(a.DesignFailure, b.DesignFailure) && sameBatchAuthority(a.Batch, b.Batch) && sameBatchAuthority(a.PreviousBatch, b.PreviousBatch) && sameCandidateAuthority(a.Candidate, b.Candidate) && sameCandidateAuthority(a.Progress, b.Progress)
}

func sameCandidateAuthority(a, b *Candidate) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.StepID == b.StepID && a.AttemptID == b.AttemptID && a.PlanRevision == b.PlanRevision && a.Generation == b.Generation && a.Target.Equal(b.Target) && a.Manifest == b.Manifest && a.Report == b.Report
}

func sameBatchAuthority(a, b *EvaluationBatch) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.ID == b.ID && a.Version == b.Version && a.Target.Equal(b.Target)
}

func sameArtifactRef(a, b *ArtifactRef) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
