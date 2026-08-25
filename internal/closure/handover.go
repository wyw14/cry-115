package closure

import (
	"fmt"
	"sync"

	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Lease struct {
	RunwayID string `json:"runway_id"`
	CycleID  string `json:"cycle_id"`
	OwnerID  string `json:"owner_id"`
	Epoch    uint64 `json:"epoch"`
}

type Handover struct {
	mu        sync.RWMutex
	leases    map[string]Lease
	snapshots *journal.SnapshotStore
}

func NewHandover(snapshots *journal.SnapshotStore) *Handover {
	return &Handover{leases: make(map[string]Lease), snapshots: snapshots}
}

func handoverKey(runwayID, cycleID string) string {
	return model.NormalizeRunwayID(runwayID) + ":" + cycleID
}

func (h *Handover) Assign(runwayID, cycleID, ownerID string) (Lease, error) {
	if runwayID == "" || cycleID == "" || ownerID == "" {
		return Lease{}, fmt.Errorf("handover identity is incomplete")
	}
	key := handoverKey(runwayID, cycleID)
	h.mu.Lock()
	lease := h.leases[key]
	lease.RunwayID = model.NormalizeRunwayID(runwayID)
	lease.CycleID = cycleID
	lease.OwnerID = ownerID
	lease.Epoch++
	h.leases[key] = lease
	h.mu.Unlock()
	if err := h.persist(); err != nil {
		return Lease{}, err
	}
	return lease, nil
}

func (h *Handover) Authorize(runwayID, cycleID, ownerID string, epoch uint64) error {
	h.mu.RLock()
	lease, ok := h.leases[handoverKey(runwayID, cycleID)]
	h.mu.RUnlock()
	if !ok {
		return fmt.Errorf("closure owner lease not found")
	}
	if lease.OwnerID != ownerID || lease.Epoch != epoch {
		return fmt.Errorf("stale closure owner lease")
	}
	return nil
}

func (h *Handover) Restore() error {
	if h.snapshots == nil {
		return fmt.Errorf("handover snapshot store is not configured")
	}
	snapshot, err := h.snapshots.Load("closure-handover")
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.leases = make(map[string]Lease)
	for key, stored := range snapshot.Closures {
		h.leases[key] = Lease{
			RunwayID: stored.RunwayID,
			CycleID:  stored.CycleID,
			OwnerID:  stored.OwnerID,
			Epoch:    stored.OwnerEpoch,
		}
	}
	h.mu.Unlock()
	return nil
}

func (h *Handover) Lease(runwayID, cycleID string) (Lease, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	lease, ok := h.leases[handoverKey(runwayID, cycleID)]
	return lease, ok
}

func (h *Handover) persist() error {
	if h.snapshots == nil {
		return fmt.Errorf("handover snapshot store is not configured")
	}
	snapshot := journal.EmptySnapshot()
	h.mu.RLock()
	for key, lease := range h.leases {
		snapshot.Closures[key] = journal.ClosureSnapshot{
			RunwayID:   lease.RunwayID,
			CycleID:    lease.CycleID,
			OwnerID:    lease.OwnerID,
			OwnerEpoch: lease.Epoch,
			State:      "active",
			Operators:  []string{lease.OwnerID},
		}
	}
	h.mu.RUnlock()
	return h.snapshots.Save("closure-handover", snapshot)
}
