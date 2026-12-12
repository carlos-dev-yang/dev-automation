package domain

import "slices"

type CheckSpec struct {
	ID             string   `json:"id"`
	Version        string   `json:"version"`
	Command        string   `json:"command"`
	Args           []string `json:"args"`
	TimeoutMillis  int64    `json:"timeout_millis"`
	Required       bool     `json:"required"`
	DefinitionHash string   `json:"definition_hash"`
	MutatesSource  bool     `json:"mutates_source"`
}

func (c CheckSpec) Valid() bool {
	return c.ID != "" && c.Version != "" && c.Command != "" && c.TimeoutMillis > 0 && c.TimeoutMillis <= 86400000 && c.DefinitionHash != "" && !c.MutatesSource
}

type CheckResult struct {
	Advisory       bool               `json:"advisory,omitempty"`
	ObservedSource *TargetObservation `json:"observed_source,omitempty"`
	ID             string             `json:"id"`
	Target         Target             `json:"target"`
	DefinitionHash string             `json:"definition_hash"`
	Verdict        Verdict            `json:"verdict"`
	Output         ArtifactRef        `json:"output"`
	SourceChanged  bool               `json:"source_changed"`
}
type EvaluationMember struct {
	Role      string      `json:"role"`
	AttemptID AttemptID   `json:"attempt_id"`
	Report    ArtifactRef `json:"report"`
}
type EvaluationBatch struct {
	ReviewDeferred  bool               `json:"review_deferred,omitempty"`
	PlanningContext *PlanningContext   `json:"planning_context,omitempty"`
	SourceChanged   bool               `json:"source_changed"`
	ID              string             `json:"id"`
	RunID           RunID              `json:"run_id"`
	StepID          StepID             `json:"step_id"`
	PlanRevision    int64              `json:"plan_revision"`
	Generation      int64              `json:"generation"`
	Version         int64              `json:"version"`
	Status          string             `json:"status"`
	Target          Target             `json:"target"`
	ContractHash    string             `json:"contract_hash"`
	Roles           []string           `json:"roles"`
	Requirements    []string           `json:"requirements"`
	Checks          []CheckSpec        `json:"checks"`
	CheckResults    []CheckResult      `json:"check_results"`
	Members         []EvaluationMember `json:"members"`
	Result          EvaluationResult   `json:"result"`
}

func (b EvaluationBatch) CheckOutcome() (EvaluationResult, bool) {
	result := EvaluationResult{Result: Pass, Reasons: []string{}}
	complete := true
	for _, spec := range b.Checks {
		index := slices.IndexFunc(b.CheckResults, func(r CheckResult) bool { return r.ID == spec.ID })
		if index < 0 {
			if spec.Required {
				complete = false
			}
			continue
		}
		r := b.CheckResults[index]
		if r.Advisory {
			result.add(Error, "advisory_not_formal: "+r.ID)
		} else if r.SourceChanged {
			result.add(Error, "check_mutated_source: "+r.ID)
		} else if r.Verdict != Pass && spec.Required {
			cause := "evidence"
			if r.Verdict == Fail {
				cause = "implementation"
			}
			result.record(r.Verdict, cause, r.ID, "check: "+r.ID)
		}
	}
	return result, complete
}
