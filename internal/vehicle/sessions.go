package vehicle

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"runwayguard/internal/model"
)

type SessionIndex struct {
	mu        sync.RWMutex
	byVehicle map[string]map[string]model.VehiclePresence
	bySession map[string]model.VehiclePresence
}

func NewSessionIndex() *SessionIndex {
	return &SessionIndex{
		byVehicle: make(map[string]map[string]model.VehiclePresence),
		bySession: make(map[string]model.VehiclePresence),
	}
}

func (s *SessionIndex) Apply(presence model.VehiclePresence) error {
	if presence.VehicleID == "" || presence.SessionID == "" || presence.RunwayID == "" || presence.CycleID == "" {
		return fmt.Errorf("vehicle session identity is incomplete")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.byVehicle[presence.VehicleID]
	if items == nil {
		items = make(map[string]model.VehiclePresence)
		s.byVehicle[presence.VehicleID] = items
	}
	items[presence.SessionID] = presence
	s.bySession[presence.SessionID] = presence
	return nil
}

func (s *SessionIndex) Clear(vehicleID, sessionID, runwayID, cycleID string, at time.Time) (model.VehiclePresence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	presence, ok := s.bySession[sessionID]
	if !ok || presence.VehicleID != vehicleID {
		return model.VehiclePresence{}, fmt.Errorf("vehicle session not found")
	}
	if presence.RunwayID != model.NormalizeRunwayID(runwayID) || presence.CycleID != cycleID {
		return model.VehiclePresence{}, fmt.Errorf("late clearance belongs to a different runway closure")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	presence.Present = false
	presence.SeenAt = at.UTC()
	s.bySession[sessionID] = presence
	s.byVehicle[vehicleID][sessionID] = presence
	return presence, nil
}

func (s *SessionIndex) Current(vehicleID string) []model.VehiclePresence {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var items []model.VehiclePresence
	for _, presence := range s.byVehicle[vehicleID] {
		if presence.Present {
			items = append(items, presence)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].RunwayID == items[j].RunwayID {
			return items[i].CycleID < items[j].CycleID
		}
		return items[i].RunwayID < items[j].RunwayID
	})
	return items
}

func (s *SessionIndex) BySession(sessionID string) (model.VehiclePresence, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	presence, ok := s.bySession[sessionID]
	return presence, ok
}
