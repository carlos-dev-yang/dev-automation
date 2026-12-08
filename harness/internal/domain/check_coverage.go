package domain

// CheckCoverageCommand shares fixed candidate/policy input validation with a
// publication command, but grants only a bounded observation, never a write.
type CheckCoverageCommand AcceptancePublishCommand

type CheckObservationQuery struct {
	CommandID string `json:"command_id"`
}

func (c CheckCoverageCommand) Validate() error { return AcceptancePublishCommand(c).Validate() }

type CheckCoverageEntry struct {
	Check       TrustedCheck            `json:"check"`
	Status      string                  `json:"status"`
	FailureCode string                  `json:"failure_code,omitempty"`
	Observation *RemoteCheckObservation `json:"observation,omitempty"`
}

// CheckCoverageReceipt covers only declared checks on the requested head.
// It is not server-required coverage, protection qualification or PR readiness.
type CheckCoverageReceipt struct {
	Server                *ServerCheckCoverage    `json:"server,omitempty"`
	Sequence              int64                   `json:"sequence"`
	Scope                 string                  `json:"scope"`
	RunID                 RunID                   `json:"run_id"`
	Actor                 string                  `json:"actor"`
	Command               CheckCoverageCommand    `json:"command"`
	Policy                IntegrationPolicyRecord `json:"policy"`
	Link                  PRLink                  `json:"link"`
	AcceptanceCheckID     int64                   `json:"acceptance_check_id,omitempty"`
	AcceptanceExternalID  string                  `json:"acceptance_external_id,omitempty"`
	PRBefore              *PRObservation          `json:"pr_before,omitempty"`
	PRAfter               *PRObservation          `json:"pr_after,omitempty"`
	Entries               []CheckCoverageEntry    `json:"entries"`
	BasisCurrent          bool                    `json:"basis_current"`
	RequirementsSatisfied bool                    `json:"requirements_satisfied"`
	FailureCode           string                  `json:"failure_code,omitempty"`
	StartedAt             int64                   `json:"started_at"`
	CompletedAt           int64                   `json:"completed_at"`
}

// EntryStatus preserves uncertainty and non-success without turning provider
// suite aggregates (which may contain optional jobs) into extra requirements.
func (r CheckCoverageReceipt) EntryStatus(e CheckCoverageEntry) string {
	if e.FailureCode != "" {
		return "unavailable"
	}
	o := e.Observation
	if o == nil {
		return "missing"
	}
	if !o.Valid() || o.AppSlug == "" || o.AppSlug == "github-actions" && o.Workflow == nil {
		return "unavailable"
	}
	if o.Repository != r.Link.Repository.Registration.Repository || o.HeadOID != r.Command.CandidateOID || o.AppID != e.Check.AppID || o.Name != e.Check.Name {
		return "mismatch"
	}
	acceptance := r.Policy.Command.Definition.AcceptanceCheck
	if acceptance != nil && *acceptance == e.Check && (r.AcceptanceCheckID <= 0 || r.AcceptanceExternalID == "" || o.ID != r.AcceptanceCheckID || o.ExternalID != r.AcceptanceExternalID) {
		return "mismatch"
	}
	// An Actions job tied to the current attempt remains a completed required
	// job while unrelated jobs run. For an external App, an unfinished suite
	// can signal a re-request whose old completed check is not yet replaced.
	if o.Status != "completed" || o.SuiteStatus != "completed" && o.Workflow == nil {
		return "pending"
	}
	if o.Conclusion != "success" {
		return "unsatisfied"
	}
	return "success"
}

func (r CheckCoverageReceipt) Satisfied() bool {
	if !r.BasisCurrent || r.FailureCode != "" {
		return false
	}
	if r.Scope == "policy_and_server_status_checks" && r.Server != nil && r.Server.Version == "server-status-checks-v2" {
		return len(r.Entries) == 0 && r.Server.Satisfied(r)
	}
	if len(r.Entries) != len(r.Policy.Command.Definition.RequiredChecks) {
		return false
	}
	for i, e := range r.Entries {
		if e.Check != r.Policy.Command.Definition.RequiredChecks[i] || r.EntryStatus(e) != "success" {
			return false
		}
	}
	return r.Scope == "policy_head_checks" && r.Server == nil || r.Scope == "policy_and_server_status_checks" && r.Server != nil && r.Server.Satisfied(r)
}

func (r CheckCoverageReceipt) Valid() bool {
	if r.RunID == "" || r.Actor == "" || r.Command.Validate() != nil || !r.Policy.Valid() || r.StartedAt <= 0 || r.CompletedAt < r.StartedAt || r.RequirementsSatisfied != r.Satisfied() {
		return false
	}
	if r.Scope != "policy_head_checks" && r.Scope != "policy_and_server_status_checks" || (r.Server == nil) != (r.Scope == "policy_head_checks") {
		return false
	}
	if r.Server != nil && r.Server.Version == "server-status-checks-v2" && len(r.Entries) != 0 {
		return false
	}
	for _, e := range r.Entries {
		if e.Status != r.EntryStatus(e) {
			return false
		}
	}
	return r.Server == nil || r.Server.Valid(r)
}
