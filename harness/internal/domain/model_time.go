package domain

import "math"

// ModelTimeBudget is an admission budget for provider process elapsed time.
// It is not provider billing time, token accounting, or a money hard cap.
func (w WorkflowSettings) ModelTimeBudget() (Budget, error) {
	var maximum int64
	for _, role := range w.Roles {
		maximum = max(maximum, role.TimeoutMillis)
	}
	if maximum <= 0 || w.BudgetCalls <= 0 || w.GateReserve < 0 || w.GateReserve >= w.BudgetCalls || w.ModelTimeBudgetMillis < 0 || w.BudgetCalls > math.MaxInt64/maximum {
		return Budget{}, ErrInvalidRequest
	}
	limit := w.ModelTimeBudgetMillis
	if limit == 0 {
		limit = w.BudgetCalls * maximum
	}
	reserve := w.GateReserve * maximum
	if reserve >= limit {
		return Budget{}, ErrInvalidRequest
	}
	return Budget{Limit: limit, GateReserve: reserve}, nil
}

func (p Plan) validModelTimeBudget() bool {
	if p.ModelTimeBudgetMillis == 0 {
		return p.ModelTimeGateReserveMillis == 0
	}
	return p.ModelTimeBudgetMillis > 0 && p.ModelTimeGateReserveMillis >= 0 && p.ModelTimeGateReserveMillis < p.ModelTimeBudgetMillis
}
