package monitor

import (
	"sort"
	"sync"
	"time"

	"runwayguard/internal/alert"
	"runwayguard/internal/closure"
	"runwayguard/internal/interlock"
	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
)

type State struct {
	Runways    map[string]model.Runway        `json:"runways"`
	Closures   map[string]closure.Cycle       `json:"closures"`
	Lighting   map[string]model.LightingScene `json:"lighting"`
	Interlocks map[string]interlock.Decision  `json:"interlocks"`
	Alerts     map[string]alert.Alert         `json:"alerts"`
	UpdatedAt  time.Time                      `json:"updated_at"`
}

type Monitor struct {
	mu    sync.RWMutex
	state State
}

func New() *Monitor {
	return &Monitor{state: State{
		Runways:    make(map[string]model.Runway),
		Closures:   make(map[string]closure.Cycle),
		Lighting:   make(map[string]model.LightingScene),
		Interlocks: make(map[string]interlock.Decision),
		Alerts:     make(map[string]alert.Alert),
	}}
}

func (m *Monitor) Runway(item model.Runway) {
	m.mu.Lock()
	m.state.Runways[item.ID] = item
	m.state.UpdatedAt = time.Now().UTC()
	m.mu.Unlock()
}

func (m *Monitor) Closure(cycle closure.Cycle) {
	m.mu.Lock()
	m.state.Closures[cycle.ID] = cycle
	m.state.UpdatedAt = time.Now().UTC()
	m.mu.Unlock()
}

func (m *Monitor) Lighting(scene model.LightingScene) {
	m.mu.Lock()
	m.state.Lighting[scene.RunwayID+":"+scene.End] = scene
	m.state.UpdatedAt = time.Now().UTC()
	m.mu.Unlock()
}

func (m *Monitor) Interlock(decision interlock.Decision) {
	m.mu.Lock()
	m.state.Interlocks[decision.RunwayID] = decision
	m.state.UpdatedAt = time.Now().UTC()
	m.mu.Unlock()
}

func (m *Monitor) Alert(item alert.Alert) {
	m.mu.Lock()
	m.state.Alerts[item.ID] = item
	m.state.UpdatedAt = time.Now().UTC()
	m.mu.Unlock()
}

func (m *Monitor) Snapshot() State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := State{
		Runways:    make(map[string]model.Runway, len(m.state.Runways)),
		Closures:   make(map[string]closure.Cycle, len(m.state.Closures)),
		Lighting:   make(map[string]model.LightingScene, len(m.state.Lighting)),
		Interlocks: make(map[string]interlock.Decision, len(m.state.Interlocks)),
		Alerts:     make(map[string]alert.Alert, len(m.state.Alerts)),
		UpdatedAt:  m.state.UpdatedAt,
	}
	for key, value := range m.state.Runways {
		result.Runways[key] = value
	}
	for key, value := range m.state.Closures {
		result.Closures[key] = value
	}
	for key, value := range m.state.Lighting {
		result.Lighting[key] = value
	}
	for key, value := range m.state.Interlocks {
		result.Interlocks[key] = value
	}
	for key, value := range m.state.Alerts {
		result.Alerts[key] = value
	}
	return result
}

func (m *Monitor) AlertList(activeOnly bool) []alert.Alert {
	state := m.Snapshot()
	var items []alert.Alert
	for _, item := range state.Alerts {
		if !activeOnly || item.Active {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].RaisedAt.After(items[j].RaisedAt) })
	return items
}

func (m *Monitor) Bind(runways interface{ Subscribe(func(model.Runway)) }, closures interface{ Subscribe(func(closure.Cycle)) }, scenes *lighting.Scenes, interlocks *interlock.Arbiter, alerts *alert.Stream) {
	if runways != nil {
		runways.Subscribe(m.Runway)
	}
	if closures != nil {
		closures.Subscribe(m.Closure)
	}
	if scenes != nil {
		scenes.Subscribe(m.Lighting)
	}
	if interlocks != nil {
		interlocks.Subscribe(m.Interlock)
	}
	if alerts != nil {
		alerts.Subscribe(m.Alert)
	}
}
