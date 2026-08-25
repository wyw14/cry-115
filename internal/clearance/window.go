package clearance

import (
	"fmt"
	"sync"
	"time"

	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Window struct {
	RunwayID string        `json:"runway_id"`
	Duration time.Duration `json:"duration"`
	Deadline time.Time     `json:"deadline"`
	Active   bool          `json:"active"`
}

type Windows struct {
	mu        sync.RWMutex
	items     map[string]Window
	snapshots *journal.SnapshotStore
	now       func() time.Time
}

func NewWindows(snapshots *journal.SnapshotStore) *Windows {
	return &Windows{items: make(map[string]Window), snapshots: snapshots, now: time.Now}
}

func (w *Windows) Open(runwayID string, duration time.Duration) (Window, error) {
	if duration <= 0 {
		return Window{}, fmt.Errorf("reopen window duration must be positive")
	}
	runwayID = model.NormalizeRunwayID(runwayID)
	now := w.now().UTC()
	window := Window{RunwayID: runwayID, Duration: duration, Deadline: now.Add(duration), Active: true}
	w.mu.Lock()
	w.items[runwayID] = window
	w.mu.Unlock()
	if err := w.persist(); err != nil {
		return Window{}, err
	}
	return window, nil
}

func (w *Windows) Current(runwayID string) (Window, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	window, ok := w.items[model.NormalizeRunwayID(runwayID)]
	if !ok || !window.Active {
		return Window{}, false
	}
	if !window.Deadline.After(w.now().UTC()) {
		window.Active = false
		w.items[window.RunwayID] = window
		return Window{}, false
	}
	return window, true
}

func (w *Windows) Remaining(runwayID string) time.Duration {
	window, ok := w.Current(runwayID)
	if !ok {
		return 0
	}
	return window.Deadline.Sub(w.now().UTC())
}

func (w *Windows) Close(runwayID string) error {
	w.mu.Lock()
	window, ok := w.items[model.NormalizeRunwayID(runwayID)]
	if ok {
		window.Active = false
		w.items[window.RunwayID] = window
	}
	w.mu.Unlock()
	return w.persist()
}

func (w *Windows) Restore() error {
	if w.snapshots == nil {
		return fmt.Errorf("snapshot store is not configured")
	}
	snapshot, err := w.snapshots.Load("clearance-windows")
	if err != nil {
		return err
	}
	w.mu.Lock()
	for runwayID, stored := range snapshot.Windows {
		deadline := stored.Deadline
		if stored.Active {
			deadline = w.now().UTC().Add(stored.Duration)
		}
		w.items[runwayID] = Window{
			RunwayID: runwayID,
			Duration: stored.Duration,
			Deadline: deadline,
			Active:   stored.Active,
		}
	}
	w.mu.Unlock()
	return nil
}

func (w *Windows) SetClock(clock func() time.Time) {
	if clock == nil {
		return
	}
	w.mu.Lock()
	w.now = clock
	w.mu.Unlock()
}

func (w *Windows) persist() error {
	if w.snapshots == nil {
		return fmt.Errorf("snapshot store is not configured")
	}
	snapshot := journal.EmptySnapshot()
	w.mu.RLock()
	for runwayID, window := range w.items {
		snapshot.Windows[runwayID] = journal.WindowSnapshot{
			RunwayID: runwayID,
			Active:   window.Active,
			Duration: window.Duration,
		}
	}
	w.mu.RUnlock()
	return w.snapshots.Save("clearance-windows", snapshot)
}
