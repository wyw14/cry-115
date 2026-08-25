package closure

import (
	"fmt"

	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
	"runwayguard/internal/vehicle"
)

type DurableInspection interface {
	Durable(runwayID, cycleID string) bool
}

type Reopen struct {
	coordinator *Coordinator
	vehicles    *vehicle.Registry
	inspections DurableInspection
	scenes      *lighting.Scenes
}

type ReopenDecision struct {
	RunwayID       string `json:"runway_id"`
	CycleID        string `json:"cycle_id"`
	VehiclesClear  bool   `json:"vehicles_clear"`
	InspectionSafe bool   `json:"inspection_safe"`
	LightingReady  bool   `json:"lighting_ready"`
	Allowed        bool   `json:"allowed"`
	Reason         string `json:"reason"`
}

func NewReopen(coordinator *Coordinator, vehicles *vehicle.Registry, inspections DurableInspection, scenes *lighting.Scenes) *Reopen {
	return &Reopen{coordinator: coordinator, vehicles: vehicles, inspections: inspections, scenes: scenes}
}

func (r *Reopen) Evaluate(runwayID, cycleID string) ReopenDecision {
	runwayID = model.NormalizeRunwayID(runwayID)
	decision := ReopenDecision{RunwayID: runwayID, CycleID: cycleID}
	decision.VehiclesClear = r.vehicles != nil && r.vehicles.AllCleared(runwayID, cycleID)
	if !decision.VehiclesClear {
		decision.Reason = "work vehicles remain in the closed area"
		return decision
	}
	decision.InspectionSafe = r.inspections != nil && r.inspections.Durable(runwayID, cycleID)
	if !decision.InspectionSafe {
		decision.Reason = "durable inspection evidence is incomplete"
		return decision
	}
	decision.LightingReady = r.scenes != nil && r.scenes.Ready(runwayID)
	if !decision.LightingReady {
		decision.Reason = "lighting scene has not completed"
		return decision
	}
	decision.Allowed = true
	decision.Reason = "all reopen barriers are satisfied"
	return decision
}

func (r *Reopen) Begin(runwayID, cycleID string) (Cycle, error) {
	decision := r.Evaluate(runwayID, cycleID)
	if !decision.Allowed {
		return Cycle{}, fmt.Errorf("reopen denied: %s", decision.Reason)
	}
	cycle, ok := r.coordinator.Get(cycleID)
	if !ok || cycle.RunwayID != decision.RunwayID {
		return Cycle{}, fmt.Errorf("closure cycle does not match runway")
	}
	return r.coordinator.MarkReopening(cycleID)
}

func (r *Reopen) Finish(cycleID string) (Cycle, error) {
	cycle, ok := r.coordinator.Get(cycleID)
	if !ok {
		return Cycle{}, fmt.Errorf("closure cycle not found")
	}
	decision := r.Evaluate(cycle.RunwayID, cycleID)
	if !decision.Allowed {
		return Cycle{}, fmt.Errorf("reopen completion denied: %s", decision.Reason)
	}
	return r.coordinator.Complete(cycleID)
}
