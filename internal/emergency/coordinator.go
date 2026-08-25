package emergency

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/interlock"
	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
	"runwayguard/internal/runway"
)

type Isolation struct {
	ID        string    `json:"id"`
	RunwayID  string    `json:"runway_id"`
	Reason    string    `json:"reason"`
	Active    bool      `json:"active"`
	OpenedAt  time.Time `json:"opened_at"`
	ClearedAt time.Time `json:"cleared_at,omitempty"`
}

type Coordinator struct {
	mu        sync.RWMutex
	items     map[string]Isolation
	runways   *runway.Availability
	interlock *interlock.Service
	lighting  *lighting.Scenes
}

func NewCoordinator(runways *runway.Availability, interlockService *interlock.Service, scenes *lighting.Scenes) *Coordinator {
	return &Coordinator{items: make(map[string]Isolation), runways: runways, interlock: interlockService, lighting: scenes}
}

func (c *Coordinator) Isolate(runwayID, reason string) (Isolation, error) {
	if runwayID == "" || reason == "" {
		return Isolation{}, fmt.Errorf("emergency isolation identity is incomplete")
	}
	runwayID = model.NormalizeRunwayID(runwayID)
	isolation := Isolation{ID: uuid.NewString(), RunwayID: runwayID, Reason: reason, Active: true, OpenedAt: time.Now().UTC()}
	if c.runways != nil {
		item, ok := c.runways.Get(runwayID)
		if !ok {
			return Isolation{}, fmt.Errorf("runway %s not found", runwayID)
		}
		barrier := item.Barrier
		barrier.Emergency = true
		if _, err := c.runways.SetBarrier(runwayID, barrier, reason); err != nil {
			return Isolation{}, err
		}
	}
	if c.interlock != nil {
		if _, err := c.interlock.Submit(runwayID, "emergency", isolation.ID, false); err != nil {
			return Isolation{}, err
		}
	}
	if c.lighting != nil {
		_, _ = c.lighting.Request(runwayID, runwayID+"A", "emergency-red", 100, 25)
	}
	c.mu.Lock()
	c.items[isolation.ID] = isolation
	c.mu.Unlock()
	return isolation, nil
}

func (c *Coordinator) Clear(isolationID string) (Isolation, error) {
	c.mu.Lock()
	isolation, ok := c.items[isolationID]
	if !ok {
		c.mu.Unlock()
		return Isolation{}, fmt.Errorf("emergency isolation not found")
	}
	isolation.Active = false
	isolation.ClearedAt = time.Now().UTC()
	c.items[isolationID] = isolation
	c.mu.Unlock()
	if c.interlock != nil {
		if _, err := c.interlock.Submit(isolation.RunwayID, "emergency", isolation.ID, true); err != nil {
			return Isolation{}, err
		}
	}
	if c.runways != nil {
		item, ok := c.runways.Get(isolation.RunwayID)
		if ok {
			barrier := item.Barrier
			barrier.Emergency = false
			if _, err := c.runways.SetBarrier(isolation.RunwayID, barrier, "emergency cleared"); err != nil {
				return Isolation{}, err
			}
		}
	}
	return isolation, nil
}

func (c *Coordinator) Active(runwayID string) []Isolation {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var items []Isolation
	for _, isolation := range c.items {
		if isolation.Active && (runwayID == "" || isolation.RunwayID == model.NormalizeRunwayID(runwayID)) {
			items = append(items, isolation)
		}
	}
	return items
}
