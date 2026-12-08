package domain

import "math"

type replaySlot struct {
	caseID, arm string
	iteration   int
}

// CompareReplay does no I/O and grants no execution or publication authority.
// verified comes from actual evidence verification, never a worker's boolean.
func CompareReplay(spec ReplaySpec, observations []ReplayObservation, verified map[ArtifactRef]bool) ReplayComparison {
	r := ReplayComparison{Quality: Pass, BudgetStatus: "unknown", Cases: []ReplayCaseComparison{}, Reasons: []string{}}
	if spec.Validate() != nil || len(observations) > 640 {
		r.Quality, r.Reasons = Error, []string{"invalid comparison contract or sample bound"}
		return r
	}
	selected := map[string]int{}
	for i, c := range spec.Cases {
		selected[c.CaseID] = i
		r.Cases = append(r.Cases, ReplayCaseComparison{CaseID: c.CaseID})
	}
	seen, executions := map[replaySlot]bool{}, map[string]bool{}
	for _, o := range observations {
		i, exists := selected[o.CaseID]
		slot := replaySlot{o.CaseID, o.Arm, o.Iteration}
		if !exists || (o.Arm != "baseline" && o.Arm != "candidate") || o.Iteration <= 0 || o.Iteration > spec.Cases[i].Iterations || !validEvolutionText(o.ExecutionID, 256) || seen[slot] || executions[o.ExecutionID] {
			r.replayIssue(Error, "invalid/duplicate sample identity")
			continue
		}
		seen[slot], executions[o.ExecutionID] = true, true
		conditions := spec.Baseline
		if o.Arm == "candidate" {
			conditions = spec.Candidate
		}
		matched, status := replaySample(spec.Cases[i], conditions, o, verified)
		if status != Pass {
			r.replayIssue(status, "incomplete/invalid sample: "+o.CaseID+"/"+o.Arm)
			continue
		}
		countReplaySample(&r.Cases[i], o.Arm, matched)
	}
	finishReplayQuality(spec, &r)
	measureReplayUsage(spec, observations, &r)
	return r
}

func (r *ReplayComparison) replayIssue(v Verdict, reason string) {
	// An invalid/incomplete comparison cannot yield a quality adoption decision.
	rank := map[Verdict]int{Pass: 0, Fail: 1, Inconclusive: 2, Error: 3}
	if rank[v] > rank[r.Quality] {
		r.Quality = v
	}
	r.Reasons = append(r.Reasons, reason)
}

func replaySample(c ReplayCaseSpec, conditions ReplayConditions, o ReplayObservation, verified map[ArtifactRef]bool) (bool, Verdict) {
	expected := map[string]Verdict{}
	for _, e := range c.Expected {
		expected[e.ID] = e.Verdict
	}
	seen := map[string]bool{}
	matched := true
	status := Pass
	for _, actual := range o.Results {
		want, exists := expected[actual.ID]
		if !exists || seen[actual.ID] || !actual.Verdict.Valid() {
			return false, Error
		}
		seen[actual.ID] = true
		if actual.Verdict == Error || (actual.Verdict == Inconclusive && status != Error) {
			status = actual.Verdict
		}
		matched = matched && actual.Verdict == want
	}
	if status != Pass {
		return false, status
	}
	if len(seen) != len(expected) || o.Conditions == nil || *o.Conditions != conditions || len(o.Evidence) == 0 || len(o.Evidence) > 32 {
		return false, Inconclusive
	}
	for _, ref := range o.Evidence {
		if !ref.Valid() || !verified[ref] {
			return false, Inconclusive
		}
	}
	return matched, Pass
}

func countReplaySample(c *ReplayCaseComparison, arm string, matched bool) {
	if arm == "baseline" {
		c.BaselineSamples++
		if matched {
			c.BaselineMatches++
		}
	} else {
		c.CandidateSamples++
		if matched {
			c.CandidateMatches++
		}
	}
}

func finishReplayQuality(spec ReplaySpec, r *ReplayComparison) {
	for i, c := range spec.Cases {
		got := r.Cases[i]
		if got.BaselineSamples != c.Iterations || got.CandidateSamples != c.Iterations {
			r.replayIssue(Inconclusive, "missing comparable iterations: "+c.CaseID)
			continue
		}
		if got.CandidateMatches < c.MinimumMatches || got.BaselineMatches-got.CandidateMatches > c.MaxRegressions {
			r.replayIssue(Fail, "acceptance/regression tolerance exceeded: "+c.CaseID)
		}
	}
}

func measureReplayUsage(spec ReplaySpec, observations []ReplayObservation, r *ReplayComparison) {
	var calls, elapsed, cost int64
	callsKnown, elapsedKnown, costKnown := true, true, true
	currency := ""
	for _, o := range observations {
		if o.Calls <= 0 || o.Calls > 1000 || !o.Usage.Valid() {
			r.replayIssue(Error, "invalid execution usage")
			callsKnown, elapsedKnown, costKnown = false, false, false
			continue
		}
		calls += o.Calls // At most 640 samples, each with at most 1000 calls.
		elapsedKnown = accumulateReplayMetric(&elapsed, o.Usage.ElapsedMillis) && elapsedKnown
		if o.Usage.CostMicros.Known {
			if currency == "" {
				currency = o.Usage.Currency
			}
			if !replayCurrency(o.Usage.Currency) || currency != o.Usage.Currency {
				costKnown = false
			}
		}
		costKnown = accumulateReplayMetric(&cost, o.Usage.CostMicros) && costKnown
	}
	r.Calls = calls
	if elapsedKnown {
		r.ElapsedMillis = KnownInt64{Known: true, Value: elapsed}
	}
	if costKnown {
		r.CostMicros, r.Currency = KnownInt64{Known: true, Value: cost}, currency
	}
	r.BudgetStatus = "within"
	if !callsKnown || !elapsedKnown || (spec.MaxCostMicros.Known && (!costKnown || currency != spec.Currency)) {
		r.BudgetStatus = "unknown"
	}
	// Known lower bounds can prove overrun even when other usage is unavailable.
	if calls > spec.MaxCalls || elapsed > spec.MaxElapsedMillis || (spec.MaxCostMicros.Known && costKnown && currency == spec.Currency && cost > spec.MaxCostMicros.Value) {
		r.BudgetStatus = "exceeded"
	}
	if r.BudgetStatus != "within" {
		r.Reasons = append(r.Reasons, "execution budget "+r.BudgetStatus)
	}
}

func accumulateReplayMetric(total *int64, value KnownInt64) bool {
	if !value.Known {
		return false
	}
	if value.Value > math.MaxInt64-*total {
		*total = math.MaxInt64
		return false
	}
	*total += value.Value
	return true
}
