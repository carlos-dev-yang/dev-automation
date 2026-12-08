package github

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"time"
)

type commitObject struct {
	SHA  string `json:"sha"`
	Tree *struct {
		SHA string `json:"sha"`
	} `json:"tree"`
	Parents []struct {
		SHA string `json:"sha"`
	} `json:"parents"`
}

func (c *Client) ReadCommit(ctx context.Context, r domain.RemoteCommitRequest) (domain.RemoteCommitObservation, error) {
	if !r.Valid() {
		return domain.RemoteCommitObservation{}, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.RemoteCommitObservation{}, err
	}
	var dto commitObject
	if err := c.readJSON(bounded, c.repositoryEndpoint(r.Repository)+"/git/commits/"+r.OID, &dto); err != nil {
		return domain.RemoteCommitObservation{}, err
	}
	if dto.SHA != r.OID || dto.Tree == nil || dto.Parents == nil || len(dto.Parents) > 16 {
		return domain.RemoteCommitObservation{}, &domain.PRReadFailure{Code: "invalid_commit"}
	}
	o := domain.RemoteCommitObservation{Repository: r.Repository, OID: dto.SHA, TreeOID: dto.Tree.SHA, Parents: []string{}, ObservedAt: time.Now().UnixMilli(), ProviderVersion: apiVersion}
	for _, parent := range dto.Parents {
		o.Parents = append(o.Parents, parent.SHA)
	}
	if !o.Valid() {
		return domain.RemoteCommitObservation{}, &domain.PRReadFailure{Code: "invalid_commit"}
	}
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.RemoteCommitObservation{}, err
	}
	return o, nil
}
