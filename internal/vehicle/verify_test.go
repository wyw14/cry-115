package vehicle_test

import (
	"testing"
	"time"

	"runwayguard/internal/closure"
	"runwayguard/internal/model"
	"runwayguard/internal/vehicle"
)

func TestVehicleClearanceCannotCrossRunwaySession(t *testing.T) {
	index := vehicle.NewSessionIndex()
	occupancy := closure.NewOccupancy()
	oldPresence := model.VehiclePresence{SessionID: "session-18", VehicleID: "inspection-4", RunwayID: "18", CycleID: "cycle-18", Zone: "south", Present: true, SeenAt: time.Now().Add(-time.Hour)}
	newPresence := model.VehiclePresence{SessionID: "session-36", VehicleID: "inspection-4", RunwayID: "36", CycleID: "cycle-36", Zone: "north", Present: true, SeenAt: time.Now()}
	if err := index.Apply(oldPresence); err != nil {
		t.Fatal(err)
	}
	if err := index.Apply(newPresence); err != nil {
		t.Fatal(err)
	}
	occupancy.Apply(oldPresence)
	occupancy.Apply(newPresence)
	cleared, err := index.Clear("inspection-4", "session-18", "18", "cycle-18", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	occupancy.Watch(cleared)
	if occupancy.AllClear("36", "cycle-36") {
		t.Fatal("late clearance from runway 18 cleared the active runway 36 session")
	}
	current, ok := index.BySession("session-36")
	if !ok || !current.Present {
		t.Fatal("current runway session was cleared by an older session event")
	}
}

