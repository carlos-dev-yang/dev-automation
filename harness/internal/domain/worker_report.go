package domain

import (
	"slices"
	"unicode/utf8"
)

type DecisionDetails struct {
	Question       string   `json:"question"`
	Options        []string `json:"options"`
	Recommendation string   `json:"recommendation"`
	Impact         string   `json:"impact"`
}

func (d DecisionDetails) Valid() bool {
	if d.Question == "" || d.Options == nil || d.Impact == "" {
		return false
	}
	for _, option := range d.Options {
		if option == "" {
			return false
		}
	}
	return true
}

type ArtifactDelivery struct {
	Format  string `json:"format"`
	Content string `json:"content"`
}

func (a ArtifactDelivery) Valid() bool {
	return slices.Contains([]string{"text", "markdown", "json"}, a.Format) && a.Content != "" && len(a.Content) <= 512<<10 && utf8.ValidString(a.Content)
}

type WorkerReport struct {
	Artifact      *ArtifactDelivery `json:"artifact,omitempty"`
	SchemaVersion string            `json:"schema_version"`
	Intent        string            `json:"intent"`
	Summary       string            `json:"summary"`
	ProgressRef   string            `json:"progress_ref"`
	Checks        []string          `json:"checks"`
	Risks         []string          `json:"risks"`
	EvidenceRefs  []string          `json:"evidence_refs"`
	Decision      *DecisionDetails  `json:"decision,omitempty"`
}

func (r WorkerReport) Validate() error {
	if r.Artifact != nil && !r.Artifact.Valid() {
		return ErrInvalidRequest
	}
	if r.SchemaVersion != "v2" || r.Summary == "" || r.ProgressRef == "" || r.Checks == nil || r.Risks == nil || r.EvidenceRefs == nil {
		return ErrInvalidRequest
	}
	switch r.Intent {
	case "completed":
		if r.Decision != nil {
			return ErrInvalidRequest
		}
	case "needs_decision":
		if r.Decision == nil || !r.Decision.Valid() {
			return ErrInvalidRequest
		}
	default:
		return ErrInvalidRequest
	}
	return nil
}
func ParseWorkerReport(raw []byte) (WorkerReport, error) {
	var report WorkerReport
	if err := DecodeStrict(raw, &report); err != nil {
		return report, err
	}
	return report, report.Validate()
}
func (r WorkerReport) Submission(reportRef string) (Submission, error) {
	if err := r.Validate(); err != nil {
		return Submission{}, err
	}
	if reportRef == "" {
		return Submission{}, ErrInvalidRequest
	}
	result := Submission{Kind: r.Intent, ProgressRef: r.ProgressRef, ReportRef: reportRef}
	if r.Decision != nil {
		details := *r.Decision
		details.Options = slices.Clone(details.Options)
		result.Decision = &details
	}
	return result, result.Validate()
}
