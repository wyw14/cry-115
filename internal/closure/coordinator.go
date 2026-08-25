package closure

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/journal"
	"runwayguard/internal/model"
	"runwayguard/internal/runway"
)

type Cycle struct {
	ID         string            `json:"id"`
	RunwayID   string            `json:"runway_id"`
	Reason     string            `json:"reason"`
	OwnerID    string            `json:"owner_id"`
	OwnerEpoch uint64            `json:"owner_epoch"`
	State      model.RunwayState `json:"state"`
	StartedAt  time.Time         `json:"started_at"`
	ClosedAt   time.Time         `json:"closed_at,omitempty"`
	ReopenedAt time.Time         `json:"reopened_at,omitempty"`
}

type Coordinator struct {
	mu       sync.RWMutex
	cycles   map[string]Cycle
	byRunway map[string]string
	runways  *runway.Availability
	journal  *journal.Store
	watchers []func(Cycle)
}

func NewCoordinator(runways *runway.Availability, store *journal.Store) *Coordinator {
	return &Coordinator{cycles: make(map[string]Cycle), byRunway: make(map[string]string), runways: runways, journal: store}
}

func (c *Coordinator) Request(runwayID, reason, ownerID string) (Cycle, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	if reason == "" || ownerID == "" {
		return Cycle{}, fmt.Errorf("closure reason and owner are required")
	}
	c.mu.Lock()
	if currentID := c.byRunway[runwayID]; currentID != "" {
		current := c.cycles[currentID]
		if current.State != model.RunwayOpen {
			c.mu.Unlock()
			return Cycle{}, fmt.Errorf("runway %s already has active closure %s", runwayID, current.ID)
		}
	}
	cycle := Cycle{
		ID:         uuid.NewString(),
		RunwayID:   runwayID,
		Reason:     reason,
		OwnerID:    ownerID,
		OwnerEpoch: 1,
		State:      model.RunwayClosing,
		StartedAt:  time.Now().UTC(),
	}
	c.cycles[cycle.ID] = cycle
	c.byRunway[runwayID] = cycle.ID
	watchers := append([]func(Cycle){}, c.watchers...)
	c.mu.Unlock()
	if c.runways != nil {
		if _, err := c.runways.Transition(runwayID, model.RunwayClosing, reason); err != nil {
			return Cycle{}, err
		}
	}
	if err := c.record(cycle, "closure.requested"); err != nil {
		return Cycle{}, err
	}
	for _, watcher := range watchers {
		watcher(cycle)
	}
	return cycle, nil
}

func (c *Coordinator) ConfirmClosed(cycleID string) (Cycle, error) {
	return c.update(cycleID, func(cycle Cycle) (Cycle, error) {
		if cycle.State != model.RunwayClosing {
			return Cycle{}, fmt.Errorf("closure is not closing")
		}
		cycle.State = model.RunwayClosed
		cycle.ClosedAt = time.Now().UTC()
		return cycle, nil
	}, "closure.closed")
}

func (c *Coordinator) MarkInspecting(cycleID string) (Cycle, error) {
	return c.update(cycleID, func(cycle Cycle) (Cycle, error) {
		if cycle.State != model.RunwayClosed {
			return Cycle{}, fmt.Errorf("closure is not closed")
		}
		cycle.State = model.RunwayInspecting
		return cycle, nil
	}, "closure.inspecting")
}

func (c *Coordinator) MarkReopening(cycleID string) (Cycle, error) {
	return c.update(cycleID, func(cycle Cycle) (Cycle, error) {
		if cycle.State != model.RunwayClosed && cycle.State != model.RunwayInspecting {
			return Cycle{}, fmt.Errorf("closure cannot begin reopening")
		}
		cycle.State = model.RunwayReopening
		return cycle, nil
	}, "closure.reopening")
}

func (c *Coordinator) Complete(cycleID string) (Cycle, error) {
	return c.update(cycleID, func(cycle Cycle) (Cycle, error) {
		if cycle.State != model.RunwayReopening {
			return Cycle{}, fmt.Errorf("closure is not reopening")
		}
		cycle.State = model.RunwayOpen
		cycle.ReopenedAt = time.Now().UTC()
		return cycle, nil
	}, "closure.completed")
}

func (c *Coordinator) Current(runwayID string) (Cycle, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	id := c.byRunway[model.NormalizeRunwayID(runwayID)]
	cycle, ok := c.cycles[id]
	return cycle, ok
}

func (c *Coordinator) Get(cycleID string) (Cycle, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	cycle, ok := c.cycles[cycleID]
	return cycle, ok
}

func (c *Coordinator) List() []Cycle {
	c.mu.RLock()
	defer c.mu.RUnlock()
	items := make([]Cycle, 0, len(c.cycles))
	for _, cycle := range c.cycles {
		items = append(items, cycle)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].StartedAt.After(items[j].StartedAt) })
	return items
}

func (c *Coordinator) Subscribe(watcher func(Cycle)) {
	if watcher == nil {
		return
	}
	c.mu.Lock()
	c.watchers = append(c.watchers, watcher)
	c.mu.Unlock()
}

func (c *Coordinator) Restore(cycle Cycle) {
	c.mu.Lock()
	c.cycles[cycle.ID] = cycle
	c.byRunway[cycle.RunwayID] = cycle.ID
	c.mu.Unlock()
}

func (c *Coordinator) update(cycleID string, change func(Cycle) (Cycle, error), kind string) (Cycle, error) {
	c.mu.Lock()
	cycle, ok := c.cycles[cycleID]
	if !ok {
		c.mu.Unlock()
		return Cycle{}, fmt.Errorf("closure cycle %s not found", cycleID)
	}
	updated, err := change(cycle)
	if err != nil {
		c.mu.Unlock()
		return Cycle{}, err
	}
	c.cycles[cycleID] = updated
	watchers := append([]func(Cycle){}, c.watchers...)
	c.mu.Unlock()
	if c.runways != nil {
		if _, err := c.runways.Transition(updated.RunwayID, updated.State, updated.Reason); err != nil {
			return Cycle{}, err
		}
	}
	if err := c.record(updated, kind); err != nil {
		return Cycle{}, err
	}
	for _, watcher := range watchers {
		watcher(updated)
	}
	return updated, nil
}

func (c *Coordinator) record(cycle Cycle, kind string) error {
	if c.journal == nil {
		return nil
	}
	event, err := model.NewEvent(cycle.RunwayID, "closure", cycle.ID, kind, cycle.ID, cycle)
	if err != nil {
		return err
	}
	_, err = c.journal.Append(event)
	return err
}
