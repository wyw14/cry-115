package model

import "fmt"

var runwayTransitions = map[RunwayState]map[RunwayState]bool{
	RunwayOpen: {
		RunwayRestricted: true,
		RunwayClosing:    true,
	},
	RunwayRestricted: {
		RunwayOpen:    true,
		RunwayClosing: true,
	},
	RunwayClosing: {
		RunwayClosed: true,
	},
	RunwayClosed: {
		RunwayInspecting: true,
		RunwayReopening:  true,
	},
	RunwayInspecting: {
		RunwayClosed:    true,
		RunwayReopening: true,
	},
	RunwayReopening: {
		RunwayOpen:   true,
		RunwayClosed: true,
	},
}

func ValidateTransition(from, to RunwayState, barrier BarrierState) error {
	if from == to {
		return nil
	}
	if (barrier.Incursion || barrier.Emergency) && to == RunwayOpen {
		return fmt.Errorf("runway safety barrier is active")
	}
	allowed := runwayTransitions[from]
	if allowed == nil || !allowed[to] {
		return fmt.Errorf("invalid runway transition %s to %s", from, to)
	}
	return nil
}

func IsOperational(state RunwayState) bool {
	return state == RunwayOpen || state == RunwayRestricted
}

func IsClosedState(state RunwayState) bool {
	return state == RunwayClosed || state == RunwayInspecting || state == RunwayReopening
}

func AllRunwayStates() []RunwayState {
	return []RunwayState{
		RunwayOpen,
		RunwayRestricted,
		RunwayClosing,
		RunwayClosed,
		RunwayInspecting,
		RunwayReopening,
	}
}
