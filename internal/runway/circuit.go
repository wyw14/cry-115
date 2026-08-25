package runway

import (
	"fmt"
	"sort"
	"sync"
)

type CircuitReservation struct {
	RunwayID  string `json:"runway_id"`
	End       string `json:"end"`
	CommandID string `json:"command_id"`
	Amps      int    `json:"amps"`
}

type Circuit struct {
	mu           sync.Mutex
	capacity     map[string]int
	reservations map[string]map[string]CircuitReservation
}

func NewCircuit(capacity map[string]int) *Circuit {
	copyCapacity := make(map[string]int, len(capacity))
	for runwayID, amps := range capacity {
		copyCapacity[runwayID] = amps
	}
	return &Circuit{capacity: copyCapacity, reservations: make(map[string]map[string]CircuitReservation)}
}

func (c *Circuit) Reserve(reservation CircuitReservation) error {
	if reservation.RunwayID == "" || reservation.End == "" || reservation.CommandID == "" || reservation.Amps <= 0 {
		return fmt.Errorf("invalid circuit reservation")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	limit, ok := c.capacity[reservation.RunwayID]
	if !ok {
		return fmt.Errorf("circuit for runway %s not found", reservation.RunwayID)
	}
	items := c.reservations[reservation.RunwayID]
	if items == nil {
		items = make(map[string]CircuitReservation)
		c.reservations[reservation.RunwayID] = items
	}
	used := 0
	for key, item := range items {
		if key != reservation.End {
			used += item.Amps
		}
	}
	if used+reservation.Amps > limit {
		return fmt.Errorf("circuit capacity exceeded: requested %d, available %d", reservation.Amps, limit-used)
	}
	items[reservation.End] = reservation
	return nil
}

func (c *Circuit) Available(runwayID, end string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	limit, ok := c.capacity[runwayID]
	if !ok {
		return 0, fmt.Errorf("circuit for runway %s not found", runwayID)
	}
	// The runway capacity is a single budget shared across both ends, so the
	// amps already drawn by every OTHER end count against this end. This end's
	// own reservation is excluded because reserving here replaces it rather
	// than adding to it (matching Reserve below).
	used := 0
	for key, item := range c.reservations[runwayID] {
		if key != end {
			used += item.Amps
		}
	}
	return limit - used, nil
}

func (c *Circuit) Commit(reservation CircuitReservation) {
	c.mu.Lock()
	items := c.reservations[reservation.RunwayID]
	if items == nil {
		items = make(map[string]CircuitReservation)
		c.reservations[reservation.RunwayID] = items
	}
	items[reservation.End] = reservation
	c.mu.Unlock()
}

func (c *Circuit) Release(runwayID, end, commandID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.reservations[runwayID]
	if items == nil {
		return false
	}
	current, ok := items[end]
	if !ok || current.CommandID != commandID {
		return false
	}
	delete(items, end)
	return true
}

func (c *Circuit) Used(runwayID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	used := 0
	for _, item := range c.reservations[runwayID] {
		used += item.Amps
	}
	return used
}

func (c *Circuit) Capacity(runwayID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.capacity[runwayID]
}

func (c *Circuit) Reservations(runwayID string) []CircuitReservation {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := make([]CircuitReservation, 0, len(c.reservations[runwayID]))
	for _, item := range c.reservations[runwayID] {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].End < items[j].End })
	return items
}
