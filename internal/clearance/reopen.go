package clearance

import (
	"fmt"
	"sync"
	"time"

	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type InspectionDurability interface {
	Durable(runwayID, cycleID string) bool
	Subscribe(func(journal.InspectionSnapshot))
}

type ReopenAuthority struct {
	mu          sync.RWMutex
	inspections InspectionDurability
	permits     *Permits
	completed   map[string]bool
}

func NewReopenAuthority(inspections InspectionDurability, permits *Permits) *ReopenAuthority {
	authority := &ReopenAuthority{inspections: inspections, permits: permits, completed: make(map[string]bool)}
	if inspections != nil {
		inspections.Subscribe(authority.onInspection)
	}
	return authority
}

func (a *ReopenAuthority) Issue(runwayID, cycleID string, duration time.Duration) (model.Permit, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	a.mu.RLock()
	completed := a.completed[runwayID+":"+cycleID]
	a.mu.RUnlock()
	if !completed {
		return model.Permit{}, fmt.Errorf("reopen permit requires durable inspection snapshot")
	}
	expiresAt := time.Time{}
	if duration > 0 {
		expiresAt = time.Now().UTC().Add(duration)
	}
	return a.permits.Issue(runwayID, "reopen", expiresAt)
}

func (a *ReopenAuthority) onInspection(snapshot journal.InspectionSnapshot) {
	a.mu.Lock()
	a.completed[snapshot.RunwayID+":"+snapshot.CycleID] = true
	a.mu.Unlock()
}
