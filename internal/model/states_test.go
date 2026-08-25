package model

import "testing"

func TestRunwayTransitionSequence(t *testing.T) {
	sequence := []RunwayState{RunwayOpen, RunwayClosing, RunwayClosed, RunwayInspecting, RunwayReopening, RunwayOpen}
	for index := 1; index < len(sequence); index++ {
		if err := ValidateTransition(sequence[index-1], sequence[index], BarrierState{}); err != nil {
			t.Fatalf("transition %s to %s failed: %v", sequence[index-1], sequence[index], err)
		}
	}
	if err := ValidateTransition(RunwayReopening, RunwayOpen, BarrierState{Emergency: true}); err == nil {
		t.Fatal("expected emergency barrier to prevent open transition")
	}
}
