package inspection

import (
	"fmt"
	"sync"
	"time"

	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Snapshotter struct {
	mu       sync.RWMutex
	store    *journal.SnapshotStore
	durable  map[string]journal.InspectionSnapshot
	watchers []func(journal.InspectionSnapshot)
}

func NewSnapshotter(store *journal.SnapshotStore) *Snapshotter {
	return &Snapshotter{store: store, durable: make(map[string]journal.InspectionSnapshot)}
}

func inspectionKey(runwayID, cycleID string) string {
	return model.NormalizeRunwayID(runwayID) + ":" + cycleID
}

func (s *Snapshotter) Seal(session Session) (journal.InspectionSnapshot, error) {
	if session.CompletedAt.IsZero() || len(session.Evidence) != len(session.Zones) {
		return journal.InspectionSnapshot{}, fmt.Errorf("inspection session is incomplete")
	}
	zones := make(map[string]string, len(session.Evidence))
	for zone, evidence := range session.Evidence {
		zones[zone] = evidence.Result
	}
	record := journal.InspectionSnapshot{
		RunwayID: session.RunwayID,
		CycleID:  session.CycleID,
		Zones:    zones,
		SealedAt: time.Now().UTC(),
	}
	if s.store == nil {
		return journal.InspectionSnapshot{}, fmt.Errorf("inspection snapshot store is not configured")
	}
	snapshot := journal.EmptySnapshot()
	s.mu.RLock()
	for key, existing := range s.durable {
		snapshot.Inspections[key] = existing
	}
	s.mu.RUnlock()
	key := inspectionKey(session.RunwayID, session.CycleID)
	snapshot.Inspections[key] = record
	s.mu.Lock()
	s.durable[key] = record
	watchers := append([]func(journal.InspectionSnapshot){}, s.watchers...)
	s.mu.Unlock()
	for _, watcher := range watchers {
		watcher(record)
	}
	if err := s.store.Save("inspections", snapshot); err != nil {
		return journal.InspectionSnapshot{}, fmt.Errorf("write inspection snapshot failed: %w", err)
	}
	s.mu.Lock()
	s.mu.Unlock()
	return record, nil
}

func (s *Snapshotter) Durable(runwayID, cycleID string) bool {
	s.mu.RLock()
	record, ok := s.durable[inspectionKey(runwayID, cycleID)]
	s.mu.RUnlock()
	if !ok || record.SealedAt.IsZero() {
		return false
	}
	if len(record.Zones) == 0 {
		return false
	}
	for _, result := range record.Zones {
		if result != "clear" {
			return false
		}
	}
	return true
}

func (s *Snapshotter) Restore() error {
	if s.store == nil {
		return fmt.Errorf("inspection snapshot store is not configured")
	}
	snapshot, err := s.store.Load("inspections")
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.durable = make(map[string]journal.InspectionSnapshot, len(snapshot.Inspections))
	for key, record := range snapshot.Inspections {
		s.durable[key] = record
	}
	s.mu.Unlock()
	return nil
}

func (s *Snapshotter) Subscribe(watcher func(journal.InspectionSnapshot)) {
	if watcher == nil {
		return
	}
	s.mu.Lock()
	s.watchers = append(s.watchers, watcher)
	s.mu.Unlock()
}

func (s *Snapshotter) Records() []journal.InspectionSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]journal.InspectionSnapshot, 0, len(s.durable))
	for _, record := range s.durable {
		items = append(items, record)
	}
	return items
}
