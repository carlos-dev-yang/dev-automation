package domain

type Issue struct {
	Cause     string  `json:"cause"`
	Condition string  `json:"condition"`
	Verdict   Verdict `json:"verdict"`
}

func (r *EvaluationResult) record(v Verdict, cause, condition, message string) {
	r.Issues = append(r.Issues, Issue{Cause: cause, Condition: condition, Verdict: v})
	r.Reasons = append(r.Reasons, message)
	rank := map[Verdict]int{Pass: 0, Inconclusive: 1, Error: 2, Fail: 3}
	if rank[v] > rank[r.Result] {
		r.Result = v
	}
}
func (r *EvaluationResult) diagnose(report Report) {
	cause := ""
	for _, f := range report.Findings {
		v := Fail
		switch f.Cause {
		case "environment", "evidence":
			v = Inconclusive
		case "implementation":
			if report.Result != Fail && f.Severity != Critical {
				continue
			}
		case "design", "authority":
		default:
			if f.Severity != Critical {
				continue
			}
		}
		r.record(v, f.Cause, report.Role, f.Cause+": "+report.Role)
		cause = f.Cause
		if f.Severity == Critical {
			r.record(Fail, f.Cause, report.Role, "critical finding: "+report.Role)
		}
	}
	if report.Result != Pass {
		r.record(report.Result, cause, report.Role, "reported "+string(report.Result)+": "+report.Role)
	}
}
func (r EvaluationResult) SoleCause(v Verdict) string {
	if len(r.Issues) == 0 || len(r.Issues) != len(r.Reasons) || r.Result != v {
		return ""
	}
	cause := r.Issues[0].Cause
	for _, i := range r.Issues {
		if i.Verdict != v || i.Cause != cause || i.Condition == "" {
			return ""
		}
	}
	return cause
}
