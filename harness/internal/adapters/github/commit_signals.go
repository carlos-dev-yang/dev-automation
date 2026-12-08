package github

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type combinedCommitStatus struct {
	SHA        string      `json:"sha"`
	Repository *repository `json:"repository"`
	Total      *int        `json:"total_count"`
	Statuses   []struct {
		ID        int64      `json:"id"`
		Context   string     `json:"context"`
		State     string     `json:"state"`
		UpdatedAt *time.Time `json:"updated_at"`
	} `json:"statuses"`
}

// ReadCommitSignals performs two bounded observations. A changing or partial
// list is unknown, never absence. This is not an atomic provider snapshot.
func (c *Client) ReadCommitSignals(ctx context.Context, r domain.CommitSignalsRequest) (domain.CommitSignals, error) {
	if !r.Valid() {
		return domain.CommitSignals{}, domain.ErrInvalidRequest
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.CommitSignals{}, err
	}
	before, err := c.readCommitSignals(bounded, r)
	if err != nil {
		return domain.CommitSignals{}, err
	}
	after, err := c.readCommitSignals(bounded, r)
	if err != nil {
		return domain.CommitSignals{}, err
	}
	if before.HasChecks != after.HasChecks || !reflect.DeepEqual(before.Statuses, after.Statuses) {
		return domain.CommitSignals{}, &domain.PRReadFailure{Code: "commit_signals_changed"}
	}
	if err := c.verifyRepository(bounded, r.Repository); err != nil {
		return domain.CommitSignals{}, err
	}
	return after, nil
}

func (c *Client) readCommitSignals(ctx context.Context, r domain.CommitSignalsRequest) (domain.CommitSignals, error) {
	o := domain.CommitSignals{Repository: r.Repository, OID: r.OID, Statuses: []domain.CommitStatus{}, ProviderVersion: apiVersion}
	endpoint := c.repositoryEndpoint(r.Repository) + "/commits/" + r.OID
	total := -1
	for page := 1; page <= 10; page++ {
		var dto combinedCommitStatus
		if err := c.readJSON(ctx, endpoint+"/status?per_page=100&page="+strconv.Itoa(page), &dto); err != nil {
			return domain.CommitSignals{}, err
		}
		if dto.SHA != r.OID || !repositoryMatches(dto.Repository, r.Repository) || dto.Total == nil || *dto.Total < 0 || *dto.Total > 1000 || dto.Statuses == nil || total >= 0 && total != *dto.Total {
			return domain.CommitSignals{}, &domain.PRReadFailure{Code: "invalid_commit_statuses"}
		}
		total = *dto.Total
		if len(dto.Statuses) != min(100, total-len(o.Statuses)) {
			return domain.CommitSignals{}, &domain.PRReadFailure{Code: "incomplete_commit_statuses"}
		}
		for _, item := range dto.Statuses {
			if item.UpdatedAt == nil {
				return domain.CommitSignals{}, &domain.PRReadFailure{Code: "invalid_commit_statuses"}
			}
			o.Statuses = append(o.Statuses, domain.CommitStatus{ID: item.ID, Context: item.Context, State: item.State, UpdatedAt: item.UpdatedAt.UnixMilli()})
		}
		if len(o.Statuses) == total {
			break
		}
	}
	var err error
	o.HasChecks, err = c.readCheckPresence(ctx, r)
	if err != nil {
		return domain.CommitSignals{}, err
	}
	o.ObservedAt = time.Now().UnixMilli()
	if len(o.Statuses) != total || !o.Valid() {
		return domain.CommitSignals{}, &domain.PRReadFailure{Code: "invalid_commit_signals"}
	}
	// Provider order is not a semantic change. Canonical order also makes
	// persisted facts reproducible without relying on pagination order.
	slices.SortFunc(o.Statuses, func(a, b domain.CommitStatus) int { return strings.Compare(a.Context, b.Context) })
	return o, nil
}

func (c *Client) readCheckPresence(ctx context.Context, r domain.CommitSignalsRequest) (bool, error) {
	// Probe every App/name, not just declared checks. Only presence is needed
	// here; detailed trust and current-attempt checks belong to ReadCurrentCheck.
	var checks struct {
		Total *int       `json:"total_count"`
		Items []checkRun `json:"check_runs"`
	}
	endpoint := c.repositoryEndpoint(r.Repository) + "/commits/" + r.OID
	if err := c.readJSON(ctx, endpoint+"/check-runs?filter=latest&per_page=1&page=1", &checks); err != nil {
		return false, err
	}
	if checks.Total == nil || *checks.Total < 0 || checks.Items == nil || len(checks.Items) != min(1, *checks.Total) {
		return false, &domain.PRReadFailure{Code: "invalid_check_presence"}
	}
	for _, check := range checks.Items {
		if check.ID <= 0 || check.HeadSHA != r.OID || check.App == nil || check.App.ID <= 0 || check.Suite == nil || check.Suite.ID <= 0 || strings.TrimSpace(check.Name) == "" {
			return false, &domain.PRReadFailure{Code: "invalid_check_presence"}
		}
	}
	return *checks.Total > 0, nil
}
