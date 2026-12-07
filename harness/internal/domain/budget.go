package domain

import "math"

type Budget struct {
	Limit       int64 `json:"limit"`
	Spent       int64 `json:"spent"`
	Reserved    int64 `json:"reserved"`
	GateReserve int64 `json:"gate_reserve"`
}

func (b *Budget) Reserve(amount int64, gate bool) error {
	if amount <= 0 || b.Limit <= 0 || b.Spent < 0 || b.Reserved < 0 || b.GateReserve < 0 {
		return ErrInvalidRequest
	}
	remaining := b.Limit - b.Spent
	if remaining < 0 || b.Reserved > remaining {
		return ErrBudgetExhausted
	}
	remaining -= b.Reserved
	if !gate {
		remaining -= b.GateReserve
	}
	if amount > remaining {
		return ErrBudgetExhausted
	}
	b.Reserved += amount
	return nil
}
func (b *Budget) Settle(reservation int64, actual KnownInt64) error {
	if reservation < 0 || reservation > b.Reserved || (actual.Known && (actual.Value < 0 || b.Spent > math.MaxInt64-actual.Value)) {
		return ErrInvalidRequest
	}
	if !actual.Known {
		return nil
	}
	b.Reserved -= reservation
	b.Spent += actual.Value
	return nil
}
