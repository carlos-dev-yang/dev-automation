package github

import (
	"context"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func (c *Client) ReadPRCheckTarget(ctx context.Context, r domain.PRCheckTargetRequest) (domain.PRCheckTargetObservation, error) {
	if !r.Valid() {
		return domain.PRCheckTargetObservation{}, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	o := domain.PRCheckTargetObservation{Version: "github-check-target-v1", Request: r, StartedAt: time.Now().UnixMilli()}
	var err error
	o.Before, err = c.ReadPR(bounded, r.PR)
	if err != nil {
		return domain.PRCheckTargetObservation{}, err
	}
	if !r.Matches(o.Before) {
		return domain.PRCheckTargetObservation{}, &domain.PRReadFailure{Code: "check_target_unavailable"}
	}
	o.Head, err = c.ReadCommitSignals(bounded, domain.CommitSignalsRequest{Repository: r.PR.Repository, OID: r.HeadOID})
	if err != nil {
		return domain.PRCheckTargetObservation{}, err
	}
	o.TestMerge, err = c.ReadCommitSignals(bounded, domain.CommitSignalsRequest{Repository: r.PR.Repository, OID: o.Before.TestMergeOID})
	if err != nil {
		return domain.PRCheckTargetObservation{}, err
	}
	o.TargetKind, o.TargetOID = "head", r.HeadOID
	if o.TestMerge.HasSignals() {
		o.TargetKind, o.TargetOID = "test_merge", o.TestMerge.OID
	}
	o.After, err = c.ReadPR(bounded, r.PR)
	if err != nil {
		return domain.PRCheckTargetObservation{}, err
	}
	o.CompletedAt = time.Now().UnixMilli()
	if !o.Valid() {
		return domain.PRCheckTargetObservation{}, &domain.PRReadFailure{Code: "check_target_changed"}
	}
	return o, nil
}
