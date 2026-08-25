package lighting

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type FaultHandler struct {
	mu       sync.RWMutex
	health   map[string]model.CircuitHealth
	critical map[string]bool
	journal  *journal.Store
	watchers []func(model.CircuitHealth)
}

func NewFaultHandler(store *journal.Store, criticalCircuits []string) *FaultHandler {
	critical := make(map[string]bool)
	for _, circuit := range criticalCircuits {
		critical[circuit] = true
	}
	return &FaultHandler{health: make(map[string]model.CircuitHealth), critical: critical, journal: store}
}

func (f *FaultHandler) Report(runwayID, circuit string, healthy bool, reason string) (model.CircuitHealth, error) {
	if runwayID == "" || circuit == "" {
		return model.CircuitHealth{}, fmt.Errorf("circuit identity is incomplete")
	}
	key := model.NormalizeRunwayID(runwayID) + ":" + circuit
	f.mu.Lock()
	current := f.health[key]
	current.RunwayID = model.NormalizeRunwayID(runwayID)
	current.Circuit = circuit
	current.Healthy = healthy
	current.Reason = reason
	current.Epoch++
	current.UpdatedAt = time.Now().UTC()
	f.health[key] = current
	watchers := append([]func(model.CircuitHealth){}, f.watchers...)
	f.mu.Unlock()
	if f.journal != nil {
		event, err := model.NewEvent(current.RunwayID, "lighting-health", circuit, "lighting.health.changed", "", current)
		if err != nil {
			return model.CircuitHealth{}, err
		}
		if _, err := f.journal.Append(event); err != nil {
			return model.CircuitHealth{}, err
		}
	}
	// Notify watchers on every health transition. Faults (unhealthy) must
	// propagate immediately so downstream subscribers can revoke affected
	// clearance permits and block the runway; recoveries (healthy) must
	// propagate so the runway can be unblocked and new scenes can reopen.
	for _, watcher := range watchers {
		watcher(current)
	}
	return current, nil
}

func (f *FaultHandler) Subscribe(watcher func(model.CircuitHealth)) {
	if watcher == nil {
		return
	}
	f.mu.Lock()
	f.watchers = append(f.watchers, watcher)
	f.mu.Unlock()
}

func (f *FaultHandler) RunwayHealthy(runwayID string) bool {
	runwayID = model.NormalizeRunwayID(runwayID)
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, health := range f.health {
		if health.RunwayID == runwayID && f.critical[health.Circuit] && !health.Healthy {
			return false
		}
	}
	return true
}

func (f *FaultHandler) List() []model.CircuitHealth {
	f.mu.RLock()
	defer f.mu.RUnlock()
	items := make([]model.CircuitHealth, 0, len(f.health))
	for _, health := range f.health {
		items = append(items, health)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].RunwayID == items[j].RunwayID {
			return items[i].Circuit < items[j].Circuit
		}
		return items[i].RunwayID < items[j].RunwayID
	})
	return items
}

func (f *FaultHandler) IsCritical(circuit string) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.critical[circuit]
}
