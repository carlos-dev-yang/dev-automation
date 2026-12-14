package kernel

import (
	"errors"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"testing"
)

func TestDeliveryReplayAndBudget(t *testing.T) {
	first := domain.Delivery{Kind: "guide", Request: "a", Hash: "x", Input: "i", Bundle: "b", Bytes: 32, Remaining: 48}
	prior := []domain.Delivery{first}
	replay := first
	if chargeDelivery(&replay, prior) != nil || !replay.Replay || replay.Remaining != 16 {
		t.Fatal(replay)
	}
	next := first
	next.Request = "b"
	if !errors.Is(chargeDelivery(&next, prior), domain.ErrInputBudget) {
		t.Fatal("unbounded reread")
	}
	next = first
	next.Hash = "other"
	if !errors.Is(chargeDelivery(&next, prior), domain.ErrConflict) {
		t.Fatal("request rebound")
	}
	next = first
	next.Bundle = "other"
	if !errors.Is(chargeDelivery(&next, prior), domain.ErrConflict) {
		t.Fatal("bundle rebound")
	}
}
