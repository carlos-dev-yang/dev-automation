package domain

import "slices"

// ModelTiming groups by requested model, keeping the observed model on the call.
// Stop confirmation is an observation, not a provider-reported exit timestamp.
type ModelTiming struct {
	Model         string `json:"requested_model"`
	Calls         int    `json:"calls"`
	Missing       int    `json:"missing"`
	Normal        int    `json:"normal"`
	WindowStops   int    `json:"window_stops"`
	RuntimeMedian *int64 `json:"runtime_median_ms"`
	RuntimeP95    *int64 `json:"runtime_p95_ms"`
	PostSubmit    int    `json:"post_submit_samples"`
	PostMedian    *int64 `json:"post_submit_median_ms"`
	PostP95       *int64 `json:"post_submit_p95_ms"`
}

func modelTimings(calls []Call) []ModelTiming {
	type samples struct {
		stats         ModelTiming
		overall, post []int64
	}
	groups := map[string]*samples{}
	var order []string
	for _, c := range calls {
		t := c.Timeline
		if t == nil {
			continue
		}
		group := groups[c.Model]
		if group == nil {
			group = &samples{stats: ModelTiming{Model: c.Model}}
			groups[c.Model] = group
			order = append(order, c.Model)
		}
		group.stats.Calls++
		if c.Tokens.Input == nil || c.Tokens.Output == nil {
			group.stats.Missing++
		}
		if t.Reason == "submission_window" {
			group.stats.WindowStops++
		}
		if t.Requested != 0 || t.Recorded == 0 || c.Elapsed == nil || c.Result != "exited" {
			continue
		}
		group.overall = append(group.overall, *c.Elapsed)
		if t.Submitted > 0 && t.Stopped >= t.Submitted {
			group.post = append(group.post, t.Stopped-t.Submitted)
		}
	}
	var result []ModelTiming
	for _, key := range order {
		group := groups[key]
		row := group.stats
		row.Normal = len(group.overall)
		row.PostSubmit = len(group.post)
		row.RuntimeMedian, row.RuntimeP95 = quantiles(group.overall)
		row.PostMedian, row.PostP95 = quantiles(group.post)
		result = append(result, row)
	}
	return result
}
func quantiles(samples []int64) (*int64, *int64) {
	n := len(samples)
	if n == 0 {
		return nil, nil
	}
	slices.Sort(samples)
	low, high := samples[(n-1)/2], samples[n/2]
	median := low + (high-low)/2
	return &median, &samples[(95*n-1)/100]
}
