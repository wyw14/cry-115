package vehicle

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Registry struct {
	mu       sync.RWMutex
	sessions map[string]model.VehiclePresence
	journal  *journal.Store
	watchers []func(model.VehiclePresence)
}

func NewRegistry(store *journal.Store) *Registry {
	return &Registry{sessions: make(map[string]model.VehiclePresence), journal: store}
}

func (r *Registry) Enter(vehicleID, runwayID, cycleID, zone string, at time.Time) (model.VehiclePresence, error) {
	if vehicleID == "" || runwayID == "" || cycleID == "" || zone == "" {
		return model.VehiclePresence{}, fmt.Errorf("vehicle presence identity is incomplete")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	presence := model.VehiclePresence{
		SessionID: uuid.NewString(),
		VehicleID: vehicleID,
		RunwayID:  model.NormalizeRunwayID(runwayID),
		CycleID:   cycleID,
		Zone:      zone,
		Present:   true,
		SeenAt:    at.UTC(),
	}
	return r.upsert(presence, "vehicle.entered")
}

func (r *Registry) Clear(sessionID, runwayID, cycleID string, at time.Time) (model.VehiclePresence, error) {
	r.mu.Lock()
	presence, ok := r.sessions[sessionID]
	if !ok {
		r.mu.Unlock()
		return model.VehiclePresence{}, fmt.Errorf("vehicle session %s not found", sessionID)
	}
	if presence.RunwayID != model.NormalizeRunwayID(runwayID) || presence.CycleID != cycleID {
		r.mu.Unlock()
		return model.VehiclePresence{}, fmt.Errorf("vehicle clearance does not match runway closure session")
	}
	if !presence.Present {
		r.mu.Unlock()
		return presence, nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	presence.Present = false
	presence.SeenAt = at.UTC()
	r.sessions[sessionID] = presence
	watchers := append([]func(model.VehiclePresence){}, r.watchers...)
	r.mu.Unlock()
	if err := r.record(presence, "vehicle.cleared"); err != nil {
		return model.VehiclePresence{}, err
	}
	for _, watcher := range watchers {
		watcher(presence)
	}
	return presence, nil
}

func (r *Registry) Heartbeat(sessionID string, at time.Time) (model.VehiclePresence, error) {
	r.mu.Lock()
	presence, ok := r.sessions[sessionID]
	if !ok {
		r.mu.Unlock()
		return model.VehiclePresence{}, fmt.Errorf("vehicle session %s not found", sessionID)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	presence.SeenAt = at.UTC()
	r.sessions[sessionID] = presence
	r.mu.Unlock()
	if err := r.record(presence, "vehicle.heartbeat"); err != nil {
		return model.VehiclePresence{}, err
	}
	return presence, nil
}

func (r *Registry) AllCleared(runwayID, cycleID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	runwayID = model.NormalizeRunwayID(runwayID)
	for _, presence := range r.sessions {
		if presence.RunwayID == runwayID && presence.CycleID == cycleID && presence.Present {
			return false
		}
	}
	return true
}

func (r *Registry) Active(runwayID, cycleID string) []model.VehiclePresence {
	r.mu.RLock()
	defer r.mu.RUnlock()
	runwayID = model.NormalizeRunwayID(runwayID)
	var items []model.VehiclePresence
	for _, presence := range r.sessions {
		if presence.RunwayID == runwayID && presence.CycleID == cycleID && presence.Present {
			items = append(items, presence)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].VehicleID < items[j].VehicleID })
	return items
}

func (r *Registry) Subscribe(watcher func(model.VehiclePresence)) {
	if watcher == nil {
		return
	}
	r.mu.Lock()
	r.watchers = append(r.watchers, watcher)
	r.mu.Unlock()
}

func (r *Registry) upsert(presence model.VehiclePresence, eventKind string) (model.VehiclePresence, error) {
	r.mu.Lock()
	r.sessions[presence.SessionID] = presence
	watchers := append([]func(model.VehiclePresence){}, r.watchers...)
	r.mu.Unlock()
	if err := r.record(presence, eventKind); err != nil {
		return model.VehiclePresence{}, err
	}
	for _, watcher := range watchers {
		watcher(presence)
	}
	return presence, nil
}

func (r *Registry) record(presence model.VehiclePresence, eventKind string) error {
	if r.journal == nil {
		return nil
	}
	event, err := model.NewEvent(presence.RunwayID, "vehicle", presence.SessionID, eventKind, presence.CycleID, presence)
	if err != nil {
		return err
	}
	_, err = r.journal.Append(event)
	return err
}
