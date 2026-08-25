package lighting

import (
	"sync"
	"sync/atomic"
	"testing"

	"runwayguard/internal/runway"
)

// TestSharedBudgetRejectsConcurrentOversubscription reproduces the low-visibility
// scenario where both ends of runway 18 request a highlight scene at the same
// time. Each request individually fits under the remaining budget, but together
// they exceed the shared runway capacity. The fix must accept at most one and
// reject the other so the combined current stays within the protection threshold.
func TestSharedBudgetRejectsConcurrentOversubscription(t *testing.T) {
	// Runway 18 has a shared capacity of 100 amps. Each end asks for 60 amps on
	// its own, so neither end alone exceeds the budget, but 60 + 60 = 120 > 100.
	circuit := runway.NewCircuit(map[string]int{"18": 100})
	scenes := NewScenes(NewBudget(circuit), nil)

	var accepted int32
	var wg sync.WaitGroup
	for _, end := range []string{"18", "36"} {
		wg.Add(1)
		go func(end string) {
			defer wg.Done()
			if _, err := scenes.Request("18", end, "approach", 50, 60); err == nil {
				atomic.AddInt32(&accepted, 1)
			}
		}(end)
	}
	wg.Wait()

	if accepted != 1 {
		t.Fatalf("expected exactly one concurrent request to be accepted, got %d", accepted)
	}
	used, capacity := NewBudget(circuit).Usage("18")
	if used > capacity {
		t.Fatalf("shared budget oversubscribed: used %d > capacity %d", used, capacity)
	}
}

// TestSameEndSequentialAdjustmentStaysSmooth ensures that successive scene
// adjustments for the same end do not double-count the end's own reservation
// against itself, so a sequence of tweaks still flows smoothly.
func TestSameEndSequentialAdjustmentStaysSmooth(t *testing.T) {
	circuit := runway.NewCircuit(map[string]int{"18": 100})
	scenes := NewScenes(NewBudget(circuit), nil)

	// An initial 40-amp scene, then successive increases that stay under the
	// shared capacity when only this end is active.
	if _, err := scenes.Request("18", "18", "medium", 50, 40); err != nil {
		t.Fatalf("initial request: %v", err)
	}
	if _, err := scenes.Request("18", "18", "high", 80, 70); err != nil {
		t.Fatalf("sequential increase to 70: %v", err)
	}
	if _, err := scenes.Request("18", "18", "low", 20, 30); err != nil {
		t.Fatalf("sequential decrease to 30: %v", err)
	}
	used, _ := NewBudget(circuit).Usage("18")
	if used != 30 {
		t.Fatalf("expected final usage 30, got %d", used)
	}
}

// TestBudgetReserveAtomicity drives many concurrent opposing-end reservations
// through Budget.Reserve directly. With a shared capacity of 100 and each end
// requesting 60 amps, the two ends can never coexist (60 + 60 = 120 > 100), so
// the combined reservation must never exceed the protection threshold. This is
// the direct check that the capacity check and the commit are completed atomically.
func TestBudgetReserveAtomicity(t *testing.T) {
	circuit := runway.NewCircuit(map[string]int{"18": 100})
	budget := NewBudget(circuit)

	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		for _, end := range []string{"18", "36"} {
			wg.Add(1)
			go func(end string) {
				defer wg.Done()
				_ = budget.Reserve("18", end, "cmd", 60)
			}(end)
		}
	}
	wg.Wait()

	used, capacity := budget.Usage("18")
	if used > capacity {
		t.Fatalf("shared budget oversubscribed: used %d > capacity %d", used, capacity)
	}
	if used%60 != 0 {
		t.Fatalf("unexpected partial reservation: used %d", used)
	}
}

