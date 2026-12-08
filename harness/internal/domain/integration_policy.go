package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"slices"
	"strings"
)

// TrustedCheck selects a provider identity, never an arbitrary worker status.
// Any-App (-1) and an unspecified App are not trusted sources.
type TrustedCheck struct {
	Name  string `json:"name"`
	AppID int64  `json:"app_id"`
}

func (c TrustedCheck) Valid() bool { return validCheckContext(c.Name) && c.AppID > 0 }

// IntegrationPolicyDefinition records requested operator requirements, not
// observed server protection or proof that an authenticated actor cannot bypass it.
type IntegrationPolicyDefinition struct {
	RequestedBaselineMode string         `json:"requested_baseline_mode"`
	ApprovalPolicy        string         `json:"approval_policy"`
	MergeStrategy         string         `json:"merge_strategy"`
	RequiredChecks        []TrustedCheck `json:"required_checks"`
	AcceptanceCheck       *TrustedCheck  `json:"acceptance_check,omitempty"`
}

func (d IntegrationPolicyDefinition) Validate() error {
	if !slices.Contains([]string{"off", "manual", "enforced"}, d.RequestedBaselineMode) || d.ApprovalPolicy != "owner_exact_candidate" || !slices.Contains([]string{"merge", "squash", "rebase"}, d.MergeStrategy) || len(d.RequiredChecks) > 32 {
		return ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, check := range d.RequiredChecks {
		if !check.Valid() || seen[check.Name] {
			return ErrInvalidRequest
		}
		seen[check.Name] = true
	}
	if d.AcceptanceCheck != nil && (!d.AcceptanceCheck.Valid() || !slices.Contains(d.RequiredChecks, *d.AcceptanceCheck)) {
		return ErrInvalidRequest
	}
	if d.RequestedBaselineMode == "enforced" && d.AcceptanceCheck == nil {
		return ErrInvalidRequest
	}
	return nil
}

type IntegrationPolicyCommand struct {
	CommandID        string                      `json:"command_id"`
	ProjectID        string                      `json:"project_id"`
	RemoteID         string                      `json:"remote_id"`
	ExpectedRevision int64                       `json:"expected_revision"`
	Definition       IntegrationPolicyDefinition `json:"definition"`
	Reason           string                      `json:"reason"`
}

func (c IntegrationPolicyCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || !ValidProjectID(c.ProjectID) || !scopeName.MatchString(c.RemoteID) || c.ExpectedRevision < 0 || c.ExpectedRevision == math.MaxInt64 || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	return c.Definition.Validate()
}

type IntegrationPolicyQuery struct {
	ProjectID string `json:"project_id"`
	RemoteID  string `json:"remote_id"`
	Revision  int64  `json:"revision"` // zero selects the latest declaration
}

func (q IntegrationPolicyQuery) Valid() bool {
	return ValidProjectID(q.ProjectID) && scopeName.MatchString(q.RemoteID) && q.Revision >= 0
}

// IntegrationPolicyRecord is append-only configuration and its approval receipt. Server
// observations, per-Run action authority, and acceptance results are separate.
type IntegrationPolicyRecord struct {
	Revision          int64                    `json:"revision"`
	Hash              string                   `json:"hash"`
	Owner             string                   `json:"owner"`
	CreatedAt         int64                    `json:"created_at"`
	WorkBranchPattern string                   `json:"work_branch_pattern"`
	Project           Project                  `json:"project"`
	Repository        PRRepositoryRecord       `json:"repository"`
	Command           IntegrationPolicyCommand `json:"command"`
}

func (r IntegrationPolicyRecord) Fingerprint() (string, error) {
	raw, err := EncodeStrict(struct {
		Project           Project                     `json:"project"`
		Repository        PRRepositoryRecord          `json:"repository"`
		WorkBranchPattern string                      `json:"work_branch_pattern"`
		Definition        IntegrationPolicyDefinition `json:"definition"`
	}{r.Project, r.Repository, r.WorkBranchPattern, r.Command.Definition})
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:]), nil
}
func (r IntegrationPolicyRecord) Valid() bool {
	c := r.Command
	repo := r.Repository
	if c.Validate() != nil || r.Revision != c.ExpectedRevision+1 || r.Owner == "" || r.CreatedAt <= 0 || r.WorkBranchPattern != "refs/heads/codex/{run_id}" || r.Project.ID != c.ProjectID || r.Project.Owner != r.Owner || repo.Owner != r.Owner || repo.Remote.Owner != r.Owner || repo.Registration.ProjectID != c.ProjectID || repo.Registration.RemoteID != c.RemoteID || !repo.Registration.Valid() || repo.Remote.Registration.ProjectID != c.ProjectID || repo.Remote.Registration.ID != c.RemoteID || !repo.Registration.Repository.MatchesEndpoint(repo.Remote.Registration.Endpoint) {
		return false
	}
	hash, err := r.Fingerprint()
	return err == nil && hash == r.Hash
}
