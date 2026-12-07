package workflow

import "github.com/carlos-dev-yang/dev-automation/harness/internal/domain"

func ParseFrame(raw []byte, boundary BlueprintBoundary) (domain.Frame, error) {
	var frame domain.Frame
	if err := domain.DecodeStrictBounded(raw, &frame, 1<<20); err != nil {
		return frame, err
	}
	if !boundary.Valid() || frame.SchemaVersion != "frame-v1" || frame.RunID != boundary.RunID || frame.PlanRevision != boundary.PlanRevision || !blueprintSet(frame.Goals, true) || !blueprintSet(frame.AcceptanceCriteria, true) || !blueprintSet(frame.Constraints, false) || frame.UnresolvedDecisions == nil || len(frame.UnresolvedDecisions) != 0 {
		return frame, domain.ErrInvalidRequest
	}
	return frame, nil
}
