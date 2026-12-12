package domain

import (
	"slices"
	"strings"
)

type IntentComparison struct {
	Batch      string    `json:"batch"`
	Producer   AttemptID `json:"producer"`
	Original   string    `json:"original"`
	Answers    []string  `json:"answers"`
	Observed   string    `json:"observed"`
	Assessment string    `json:"assessment"`
}

type ObservationBasis struct {
	Batch    string
	Producer AttemptID
	Original string
	Answers  []string
	Checks   []CheckSpec
	Results  []CheckResult
}

func (c EvaluationContract) formalObservation(id string, evidence map[string]bool) (string, Verdict) {
	if c.Basis == nil {
		return "", Inconclusive
	}
	spec := slices.IndexFunc(c.Basis.Checks, func(s CheckSpec) bool { return s.ID == id && s.Required })
	if spec < 0 {
		return "", Inconclusive
	}
	var found string
	for _, r := range c.Basis.Results {
		if r.ID != id {
			continue
		}
		if found != "" || !r.Target.Equal(c.Target) || r.Advisory || r.SourceChanged || r.DefinitionHash != c.Basis.Checks[spec].DefinitionHash || !r.Verdict.Valid() {
			return "", Error
		}
		if !r.Output.Valid() || r.Output.ID == c.CandidateEvidence || !evidence[r.Output.ID] {
			return "", Inconclusive
		}
		if r.Verdict != Pass {
			return "", r.Verdict
		}
		found = r.Output.ID
	}
	if found == "" {
		return "", Inconclusive
	}
	return found, Pass
}
func (c EvaluationContract) verifyObservations(evidence map[string]bool, result *EvaluationResult) {
	for _, id := range RequiredObservations(c.Requirements) {
		if _, v := c.formalObservation(id, evidence); v != Pass {
			result.add(v, "observation: "+id)
		}
	}
}
func (c EvaluationContract) compareIntent(r Report, evidence map[string]bool) bool {
	a, b := r.Comparison, c.Basis
	if a == nil || a.Answers == nil || b == nil || b.Original == "" || a.Original != b.Original || a.Batch != b.Batch || a.Producer != b.Producer || !slices.Equal(a.Answers, b.Answers) || strings.TrimSpace(a.Assessment) == "" {
		return false
	}
	if !slices.Contains(r.EvidenceRefs, a.Observed) || !evidence[a.Observed] || a.Observed == c.CandidateEvidence {
		return false
	}
	if c.Target.Kind == TargetArtifact {
		return c.Target.Artifact.ID == a.Observed
	}
	for _, check := range b.Checks {
		if id, v := c.formalObservation(check.ID, evidence); v == Pass && id == a.Observed {
			return true
		}
	}
	return false
}
