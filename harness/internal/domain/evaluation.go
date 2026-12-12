package domain

import (
	"fmt"
	"slices"
)

type TargetKind string

const (
	TargetCommit   TargetKind = "commit"
	TargetArtifact TargetKind = "artifact"
)

type CommitTarget struct {
	RepoID string `json:"repo_id"`
	OID    string `json:"oid"`
}
type ArtifactTarget struct {
	ID          string `json:"artifact_id"`
	ContentHash string `json:"content_hash"`
}
type Target struct {
	Kind     TargetKind      `json:"kind"`
	Commit   *CommitTarget   `json:"commit,omitempty"`
	Artifact *ArtifactTarget `json:"artifact,omitempty"`
}

// TargetObservation is collected by the harness after owned execution stops.
// A worker's declared target is not a physical source observation.
type TargetObservation struct {
	Target Target `json:"target"`
	Dirty  bool   `json:"dirty"`
}

func (t Target) Valid() bool {
	switch t.Kind {
	case TargetCommit:
		return t.Commit != nil && t.Artifact == nil && t.Commit.RepoID != "" && t.Commit.OID != ""
	case TargetArtifact:
		return t.Artifact != nil && t.Commit == nil && t.Artifact.ID != "" && t.Artifact.ContentHash != ""
	default:
		return false
	}
}
func (t Target) Equal(other Target) bool {
	if !t.Valid() || !other.Valid() || t.Kind != other.Kind {
		return false
	}
	if t.Kind == TargetCommit {
		return *t.Commit == *other.Commit
	}
	return *t.Artifact == *other.Artifact
}

type Verdict string

const (
	Pass         Verdict = "PASS"
	Fail         Verdict = "FAIL"
	Error        Verdict = "ERROR"
	Inconclusive Verdict = "INCONCLUSIVE"
)

func (v Verdict) Valid() bool { return v == Pass || v == Fail || v == Error || v == Inconclusive }

type Severity string

const (
	Critical Severity = "CRITICAL"
	Medium   Severity = "MEDIUM"
	Low      Severity = "LOW"
)

const IntentReview = "Cite the current manifest and a passing required check output (or the reviewed artifact) in evidence_refs. Supply comparison with batch ID, producer Attempt ID, exact original request text, ordered correction answers, observed evidence ID and your assessment of the actual outcome against the request. Read the original user request and corrections independently. Reject a design that omits, contradicts or expands them, even when implementation matches it. Mark confirmed mismatches as design findings."
const FalseSuccess = "Required formal checks: valid-success confirms the intended result, false-success must reject a prohibited result, unaffected-exception preserves the allowed exception. Mark missing observations unreviewed."

type Finding struct {
	Cause    string   `json:"cause,omitempty"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
}
type Coverage struct {
	Reviewed   []string `json:"reviewed"`
	Unreviewed []string `json:"unreviewed"`
}
type Report struct {
	Comparison    *IntentComparison `json:"comparison,omitempty"`
	SchemaVersion string            `json:"schema_version"`
	Role          string            `json:"role"`
	Target        Target            `json:"target"`
	ContractHash  string            `json:"contract_hash"`
	Result        Verdict           `json:"result"`
	Coverage      Coverage          `json:"coverage"`
	Findings      []Finding         `json:"findings"`
	EvidenceRefs  []string          `json:"evidence_refs"`
}

func (r Report) Validate() error {
	if r.Role == "" || !r.Target.Valid() || r.ContractHash == "" || !r.Result.Valid() || r.Findings == nil || r.EvidenceRefs == nil || r.Coverage.Reviewed == nil || r.Coverage.Unreviewed == nil {
		return ErrInvalidRequest
	}
	for _, f := range r.Findings {
		if !slices.Contains([]string{"", "design", "implementation", "environment", "evidence", "authority"}, f.Cause) || f.Message == "" || (f.Severity != Critical && f.Severity != Medium && f.Severity != Low) {
			return ErrInvalidRequest
		}
	}
	return nil
}
func ParseReport(data []byte) (Report, error) {
	var r Report
	if err := DecodeStrict(data, &r); err != nil {
		return r, err
	}
	if r.SchemaVersion != "v2" {
		return r, fmt.Errorf("%w: report schema", ErrInvalidRequest)
	}
	return r, r.Validate()
}

type EvaluationContract struct {
	Basis               *ObservationBasis
	CandidateEvidence   string
	Target              Target
	ContractHash        string
	Roles, Requirements []string
}
type EvaluationResult struct {
	Result  Verdict  `json:"result"`
	Reasons []string `json:"reasons"`
}

func Evaluate(c EvaluationContract, reports []Report, evidence map[string]bool) EvaluationResult {
	result := EvaluationResult{Result: Pass, Reasons: []string{}}
	if !c.Target.Valid() || c.ContractHash == "" || len(c.Roles) == 0 {
		return EvaluationResult{Result: Error, Reasons: []string{"invalid evaluation contract"}}
	}
	c.verifyObservations(evidence, &result)
	seen := make(map[string]bool)
	for _, r := range reports {
		if seen[r.Role] || !slices.Contains(c.Roles, r.Role) {
			result.add(Error, "unexpected/duplicate role")
			continue
		}
		seen[r.Role] = true
		evaluateReport(c, r, evidence, &result)
	}
	for _, role := range c.Roles {
		if !seen[role] {
			result.add(Inconclusive, "missing role: "+role)
		}
	}
	return result
}
func evaluateReport(c EvaluationContract, r Report, evidence map[string]bool, result *EvaluationResult) {
	if r.Validate() != nil || !r.Target.Equal(c.Target) || r.ContractHash != c.ContractHash {
		result.add(Error, "invalid or stale report: "+r.Role)
		return
	}
	if c.CandidateEvidence != "" && !slices.Contains(r.EvidenceRefs, c.CandidateEvidence) {
		result.add(Inconclusive, "candidate evidence missing: "+r.Role)
	}
	if slices.Contains(c.Requirements, IntentReview) && !c.compareIntent(r, evidence) {
		result.add(Inconclusive, "intent observation missing: "+r.Role)
	}
	if len(r.EvidenceRefs) == 0 {
		result.add(Inconclusive, "no evidence: "+r.Role)
	}
	for _, ref := range r.EvidenceRefs {
		if !evidence[ref] {
			result.add(Inconclusive, "evidence unavailable: "+ref)
		}
	}
	for _, req := range c.Requirements {
		if !slices.Contains(r.Coverage.Reviewed, req) {
			result.add(Inconclusive, "coverage missing: "+req)
		}
	}
	if len(r.Coverage.Unreviewed) > 0 {
		result.add(Inconclusive, "unreviewed scope")
	}
	for _, f := range r.Findings {
		if f.Cause == "implementation" && (r.Result == Fail || f.Severity == Critical) {
			result.add(Fail, "implementation: "+r.Role)
		}
		if f.Cause == "design" || f.Cause == "authority" {
			result.add(Fail, f.Cause+": "+r.Role)
		}
		if f.Cause == "environment" || f.Cause == "evidence" {
			result.add(Inconclusive, f.Cause+": "+r.Role)
		}
		if f.Severity == Critical {
			result.add(Fail, "critical finding: "+r.Role)
		}
	}
	if r.Result != Pass {
		result.add(r.Result, "reported "+string(r.Result)+": "+r.Role)
	}
}
func (r *EvaluationResult) add(v Verdict, reason string) {
	r.Reasons = append(r.Reasons, reason)
	// A confirmed quality failure survives concurrent collection/schema errors.
	rank := map[Verdict]int{Pass: 0, Inconclusive: 1, Error: 2, Fail: 3}
	if rank[v] > rank[r.Result] {
		r.Result = v
	}
}
