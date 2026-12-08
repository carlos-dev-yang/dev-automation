package github

import (
	"context"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type actionsRun struct {
	ID             int64       `json:"id"`
	WorkflowID     int64       `json:"workflow_id"`
	Number         int64       `json:"run_number"`
	Attempt        int64       `json:"run_attempt"`
	SuiteID        int64       `json:"check_suite_id"`
	HeadOID        string      `json:"head_sha"`
	Event          string      `json:"event"`
	Repository     *repository `json:"repository"`
	HeadRepository *repository `json:"head_repository"`
}
type actionsRunPage struct {
	Total *int         `json:"total_count"`
	Runs  []actionsRun `json:"workflow_runs"`
}
type actionsJob struct {
	ID         int64   `json:"id"`
	RunID      int64   `json:"run_id"`
	Attempt    *int64  `json:"run_attempt"`
	HeadOID    string  `json:"head_sha"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
	CheckURL   string  `json:"check_run_url"`
}
type actionsJobPage struct {
	Total *int         `json:"total_count"`
	Jobs  []actionsJob `json:"jobs"`
}

func (c *Client) readActionsOrigin(ctx context.Context, o domain.RemoteCheckObservation) (*domain.CheckWorkflowOrigin, error) {
	root := c.repositoryEndpoint(o.Repository)
	q := url.Values{"head_sha": {o.HeadOID}, "check_suite_id": {strconv.FormatInt(o.SuiteID, 10)}}
	runs, err := c.readActionsRuns(ctx, root+"/actions/runs", q, o, 0)
	if err != nil {
		return nil, err
	}
	if len(runs) != 1 {
		return nil, originFailure()
	}
	var source actionsRun
	for _, run := range runs {
		source = run
	}
	if source.SuiteID != o.SuiteID || !domain.EligibleCheckWorkflowEvent(source.Event) {
		return nil, originFailure()
	}
	if err := c.requireLatestActionsRun(ctx, o, source); err != nil {
		return nil, err
	}
	if err := c.requireActionsRun(ctx, o, source); err != nil {
		return nil, err
	}
	job, err := c.currentActionsJob(ctx, o, source)
	if err != nil {
		return nil, err
	}
	if err := c.requireActionsRun(ctx, o, source); err != nil {
		return nil, err
	}
	if err := c.requireLatestActionsRun(ctx, o, source); err != nil {
		return nil, err
	}
	return &domain.CheckWorkflowOrigin{WorkflowID: source.WorkflowID, RunID: source.ID, RunNumber: source.Number, Attempt: source.Attempt, SuiteID: source.SuiteID, CheckID: o.ID, JobID: job, Event: source.Event, ObservedAt: time.Now().UnixMilli()}, nil
}
func originFailure() error { return &domain.PRReadFailure{Code: "workflow_source_unconfirmed"} }
func validActionsRun(r actionsRun, o domain.RemoteCheckObservation, workflow int64) bool {
	return r.ID > 0 && r.WorkflowID > 0 && (workflow == 0 || workflow == r.WorkflowID) && r.Number > 0 && r.Attempt > 0 && r.SuiteID > 0 && r.HeadOID == o.HeadOID && r.Event != "" && len(r.Event) <= 128 && repositoryMatches(r.Repository, o.Repository) && repositoryMatches(r.HeadRepository, o.Repository)
}
func (c *Client) readActionsRuns(ctx context.Context, endpoint string, q url.Values, o domain.RemoteCheckObservation, workflow int64) (map[int64]actionsRun, error) {
	seen := map[int64]actionsRun{}
	total := -1
	for page := 1; page <= 10; page++ {
		q.Set("per_page", "100")
		q.Set("page", strconv.Itoa(page))
		var dto actionsRunPage
		if err := c.readJSON(ctx, endpoint+"?"+q.Encode(), &dto); err != nil {
			return nil, err
		}
		// Filtered Actions searches cap results at 1000. At the boundary completeness
		// cannot be established, so do not infer a latest run from a truncated set.
		if dto.Total == nil || *dto.Total < 0 || *dto.Total >= 1000 || dto.Runs == nil || len(dto.Runs) > 100 || total >= 0 && total != *dto.Total {
			return nil, originFailure()
		}
		total = *dto.Total
		for _, run := range dto.Runs {
			_, duplicate := seen[run.ID]
			if duplicate || !validActionsRun(run, o, workflow) {
				return nil, originFailure()
			}
			seen[run.ID] = run
		}
		if len(seen) > total {
			return nil, originFailure()
		}
		if len(seen) == total {
			return seen, nil
		}
		if len(dto.Runs) < 100 {
			return nil, originFailure()
		}
	}
	return nil, originFailure()
}
func (c *Client) requireLatestActionsRun(ctx context.Context, o domain.RemoteCheckObservation, expected actionsRun) error {
	endpoint := c.repositoryEndpoint(o.Repository) + "/actions/workflows/" + strconv.FormatInt(expected.WorkflowID, 10) + "/runs"
	runs, err := c.readActionsRuns(ctx, endpoint, url.Values{"head_sha": {o.HeadOID}}, o, expected.WorkflowID)
	if err != nil {
		return err
	}
	selected, found := runs[expected.ID]
	if !found || !reflect.DeepEqual(selected, expected) {
		return originFailure()
	}
	for _, run := range runs {
		if run.ID != expected.ID && run.Number >= expected.Number {
			return originFailure()
		}
	}
	return nil
}
func (c *Client) requireActionsRun(ctx context.Context, o domain.RemoteCheckObservation, expected actionsRun) error {
	var actual actionsRun
	if err := c.readJSON(ctx, c.repositoryEndpoint(o.Repository)+"/actions/runs/"+strconv.FormatInt(expected.ID, 10), &actual); err != nil {
		return err
	}
	if !validActionsRun(actual, o, expected.WorkflowID) || !reflect.DeepEqual(actual, expected) {
		return originFailure()
	}
	return nil
}
func (c *Client) currentActionsJob(ctx context.Context, o domain.RemoteCheckObservation, run actionsRun) (int64, error) {
	endpoint := c.repositoryEndpoint(o.Repository) + "/actions/runs/" + strconv.FormatInt(run.ID, 10) + "/attempts/" + strconv.FormatInt(run.Attempt, 10) + "/jobs"
	// Compare provider URLs only; never follow them or forward credentials there.
	checkURL := "https://api.github.com/repos/" + o.Repository.Owner + "/" + o.Repository.Name + "/check-runs/" + strconv.FormatInt(o.ID, 10)
	seen := map[int64]bool{}
	var match int64
	total := -1
	for page := 1; page <= 10; page++ {
		var dto actionsJobPage
		if err := c.readJSON(ctx, endpoint+"?per_page=100&page="+strconv.Itoa(page), &dto); err != nil {
			return 0, err
		}
		if dto.Total == nil || *dto.Total < 0 || *dto.Total > 1000 || dto.Jobs == nil || len(dto.Jobs) > 100 || total >= 0 && total != *dto.Total {
			return 0, originFailure()
		}
		total = *dto.Total
		for _, job := range dto.Jobs {
			if seen[job.ID] || !jobBelongsToAttempt(job, run, o.HeadOID) {
				return 0, originFailure()
			}
			seen[job.ID] = true
			if job.CheckURL == checkURL {
				if match != 0 || job.Name != o.Name || job.Status != o.Status || (job.Conclusion == nil && o.Conclusion != "") || (job.Conclusion != nil && *job.Conclusion != o.Conclusion) {
					return 0, originFailure()
				}
				match = job.ID
			}
		}
		if len(seen) > total {
			return 0, originFailure()
		}
		if len(seen) == total {
			if match == 0 {
				return 0, originFailure()
			}
			return match, nil
		}
		if len(dto.Jobs) < 100 {
			return 0, originFailure()
		}
	}
	return 0, originFailure()
}

func jobBelongsToAttempt(job actionsJob, run actionsRun, head string) bool {
	// The attempt-specific endpoint binds membership. Per-job run_attempt is
	// optional, but a conflicting value cannot override that binding.
	return job.ID > 0 && job.RunID == run.ID && (job.Attempt == nil || *job.Attempt == run.Attempt) && job.HeadOID == head
}
