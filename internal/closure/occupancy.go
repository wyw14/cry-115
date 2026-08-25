package closure

import (
	"sort"
	"sync"

	"runwayguard/internal/model"
)

type Occupancy struct {
	mu      sync.RWMutex
	byCycle map[string]map[string]model.VehiclePresence
}

func NewOccupancy() *Occupancy {
	return &Occupancy{byCycle: make(map[string]map[string]model.VehiclePresence)}
}

func occupancyKey(runwayID, cycleID string) string {
	return model.NormalizeRunwayID(runwayID) + ":" + cycleID
}

func (o *Occupancy) Apply(presence model.VehiclePresence) {
	key := occupancyKey(presence.RunwayID, presence.CycleID)
	o.mu.Lock()
	items := o.byCycle[key]
	if items == nil {
		items = make(map[string]model.VehiclePresence)
		o.byCycle[key] = items
	}
	items[presence.SessionID] = presence
	o.mu.Unlock()
}

func (o *Occupancy) Clear(runwayID, cycleID, sessionID string) bool {
	key := occupancyKey(runwayID, cycleID)
	o.mu.Lock()
	defer o.mu.Unlock()
	items := o.byCycle[key]
	presence, ok := items[sessionID]
	if !ok || presence.RunwayID != model.NormalizeRunwayID(runwayID) || presence.CycleID != cycleID {
		return false
	}
	presence.Present = false
	items[sessionID] = presence
	return true
}

func (o *Occupancy) Present(runwayID, cycleID string) []model.VehiclePresence {
	key := occupancyKey(runwayID, cycleID)
	o.mu.RLock()
	defer o.mu.RUnlock()
	var items []model.VehiclePresence
	for _, presence := range o.byCycle[key] {
		if presence.Present {
			items = append(items, presence)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].VehicleID < items[j].VehicleID })
	return items
}

func (o *Occupancy) AllClear(runwayID, cycleID string) bool {
	return len(o.Present(runwayID, cycleID)) == 0
}

func (o *Occupancy) Watch(presence model.VehiclePresence) {
	if presence.Present {
		o.Apply(presence)
		return
	}
	o.Clear(presence.RunwayID, presence.CycleID, presence.SessionID)
}
