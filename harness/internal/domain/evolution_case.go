package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
)

type CaseExpectation struct {
	ID          string  `json:"id"`
	Verdict     Verdict `json:"verdict"`
	Description string  `json:"description"`
}
type CaseFixtureInput struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}
type CaseFixture struct {
	Name string      `json:"name"`
	Body ArtifactRef `json:"body"`
}
type CaseCommand struct {
	Assertions    []ReplayAssertion  `json:"assertions,omitempty"`
	CommandID     string             `json:"command_id"`
	Finding       FindingVersion     `json:"finding"`
	AttemptID     AttemptID          `json:"attempt_id,omitempty"`
	Name          string             `json:"name"`
	Input         string             `json:"input"`
	RedactionNote string             `json:"redaction_note"`
	Expected      []CaseExpectation  `json:"expected"`
	Environment   string             `json:"environment"`
	ExternalMode  string             `json:"external_mode"`
	Fixtures      []CaseFixtureInput `json:"fixtures"`
}

func (c CaseCommand) Validate() error {
	if !ValidReplayAssertions(c.Assertions, c.Expected) {
		return ErrInvalidRequest
	}
	if !validEvolutionText(c.CommandID, 256) || !validEvolutionText(c.Finding.ID, 256) || c.Finding.Version <= 0 || !validEvolutionText(c.Name, 256) || !validEvolutionText(c.Input, 65536) || !validEvolutionText(c.RedactionNote, 4096) || !validEvolutionText(c.Environment, 4096) || len(c.AttemptID) > 256 || len(c.Expected) == 0 || len(c.Expected) > 32 || c.Fixtures == nil || len(c.Fixtures) > 8 {
		return ErrInvalidRequest
	}
	if !slices.Contains([]string{"none", "substituted"}, c.ExternalMode) || (c.ExternalMode == "substituted" && len(c.Fixtures) == 0) || (c.ExternalMode == "none" && len(c.Fixtures) > 0) {
		return ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, e := range c.Expected {
		if !validEvolutionText(e.ID, 256) || !e.Verdict.Valid() || !validEvolutionText(e.Description, 4096) || seen[e.ID] {
			return ErrInvalidRequest
		}
		seen[e.ID] = true
	}
	seen = map[string]bool{}
	for _, f := range c.Fixtures {
		if !validEvolutionText(f.Name, 256) || !validEvolutionText(f.Content, 16384) || seen[f.Name] {
			return ErrInvalidRequest
		}
		seen[f.Name] = true
	}
	return nil
}
func (c CaseCommand) Hash() (string, error) {
	raw, err := EncodeStrict(c)
	if err != nil {
		return "", err
	}
	if len(raw) > 1<<20 {
		return "", ErrInvalidRequest
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:]), nil
}

// CaseSource captures historical references, never raw prompts or credentials.
// RunInitialBase is not a claim about the exact filesystem at Attempt entry.
type CaseSource struct {
	RunID           RunID                   `json:"run_id,omitempty"`
	RepoID          string                  `json:"repo_id,omitempty"`
	PlanRevision    int64                   `json:"plan_revision,omitempty"`
	Workflow        string                  `json:"workflow,omitempty"`
	WorkflowVersion string                  `json:"workflow_version,omitempty"`
	PlanSnapshot    ArtifactRef             `json:"plan_snapshot"`
	Contract        ArtifactRef             `json:"contract"`
	TrustSources    []TrustSourceRef        `json:"trust_sources"`
	AttemptID       AttemptID               `json:"attempt_id,omitempty"`
	ExecutionInput  ArtifactRef             `json:"execution_input"`
	Manifest        *ExecutionInputManifest `json:"manifest,omitempty"`
	Usage           ExecutionUsage          `json:"usage"`
	RunInitialBase  KnownString             `json:"run_initial_base"`
	BaseKind        string                  `json:"base_kind"`
	Missing         []string                `json:"missing"`
}
type EvolutionCase struct {
	Assertions    []ReplayAssertion `json:"assertions,omitempty"`
	ID            string            `json:"id"`
	ProjectID     string            `json:"project_id"`
	Actor         string            `json:"actor"`
	CommandID     string            `json:"command_id"`
	CommandHash   string            `json:"command_hash"`
	Finding       FindingVersion    `json:"finding"`
	Name          string            `json:"name"`
	Input         ArtifactRef       `json:"input"`
	RedactionNote string            `json:"redaction_note"`
	Expected      []CaseExpectation `json:"expected"`
	Environment   string            `json:"environment"`
	ExternalMode  string            `json:"external_mode"`
	Fixtures      []CaseFixture     `json:"fixtures"`
	Source        CaseSource        `json:"source"`
	CreatedAt     int64             `json:"created_at"`
}
type CasePage struct {
	Cases   []EvolutionCase `json:"cases"`
	NextID  string          `json:"next_id"`
	HasMore bool            `json:"has_more"`
}
type ReplayReadiness struct {
	CaseID    string   `json:"case_id"`
	Supported bool     `json:"supported"`
	Reasons   []string `json:"reasons"`
}
