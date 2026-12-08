package candidate

import (
	"reflect"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func validateRecoveryCapture(r domain.CandidateCapture, contract domain.ExecutionContract) error {
	if !reflect.DeepEqual(r.Plan.Recovery, contract.Recovery) {
		return domain.ErrConflict
	}
	recovery := r.Plan.Recovery
	if recovery == nil {
		return nil
	}
	if contract.Development == nil || !reflect.DeepEqual(r.Plan.Development, contract.Development) || r.Plan.Workflow != "dev-feature" || r.Plan.Phase != "execution" || !recovery.Valid(r.Run.ID, r.Run.PlanRevision, contract.Development.Blueprint.Candidate.PlanRevision) {
		return domain.ErrConflict
	}
	failed := recovery.Failure.Candidate
	if failed.Target.Commit.RepoID != r.Run.Request.RepoID || failed.Generation != r.Attempt.Generation {
		return domain.ErrConflict
	}
	if r.Step.Ordinal == 0 {
		if r.Step.Spec.Name != "recovery:"+recovery.OriginStep || r.Progress != nil {
			return domain.ErrConflict
		}
	} else if r.Step.Ordinal < 0 || r.Progress == nil || r.Step.Spec.Name == "recovery:"+recovery.OriginStep {
		return domain.ErrConflict
	}
	return nil
}
