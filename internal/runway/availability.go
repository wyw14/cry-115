package runway

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Availability struct {
	mu       sync.RWMutex
	runways  map[string]model.Runway
	journal  *journal.Store
	watchers []func(model.Runway)
}

func NewAvailability(store *journal.Store, initial []model.Runway) *Availability {
	manager := &Availability{runways: make(map[string]model.Runway), journal: store}
	for _, item := range initial {
		item.ID = model.NormalizeRunwayID(item.ID)
		item.Ends = model.CloneStrings(item.Ends)
		if item.State == "" {
			item.State = model.RunwayOpen
		}
		if item.UpdatedAt.IsZero() {
			item.UpdatedAt = time.Now().UTC()
		}
		manager.runways[item.ID] = item
	}
	return manager
}

func (a *Availability) Get(runwayID string) (model.Runway, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	item, ok := a.runways[model.NormalizeRunwayID(runwayID)]
	item.Ends = model.CloneStrings(item.Ends)
	return item, ok
}

func (a *Availability) List() []model.Runway {
	a.mu.RLock()
	defer a.mu.RUnlock()
	items := make([]model.Runway, 0, len(a.runways))
	for _, item := range a.runways {
		item.Ends = model.CloneStrings(item.Ends)
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

func (a *Availability) Transition(runwayID string, target model.RunwayState, reason string) (model.Runway, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	a.mu.Lock()
	item, ok := a.runways[runwayID]
	if !ok {
		a.mu.Unlock()
		return model.Runway{}, fmt.Errorf("runway %s not found", runwayID)
	}
	if err := model.ValidateTransition(item.State, target, item.Barrier); err != nil {
		a.mu.Unlock()
		return model.Runway{}, err
	}
	previous := item.State
	item.State = target
	item.Revision++
	item.UpdatedAt = time.Now().UTC()
	a.runways[runwayID] = item
	watchers := append([]func(model.Runway){}, a.watchers...)
	a.mu.Unlock()
	if a.journal != nil {
		event, err := model.NewEvent(runwayID, "runway", runwayID, "runway.state.changed", "", map[string]any{
			"from":     previous,
			"to":       target,
			"reason":   reason,
			"revision": item.Revision,
		})
		if err != nil {
			return model.Runway{}, err
		}
		if _, err := a.journal.Append(event); err != nil {
			return model.Runway{}, err
		}
	}
	for _, watcher := range watchers {
		watcher(item)
	}
	return item, nil
}

func (a *Availability) SetBarrier(runwayID string, barrier model.BarrierState, reason string) (model.Runway, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	a.mu.Lock()
	item, ok := a.runways[runwayID]
	if !ok {
		a.mu.Unlock()
		return model.Runway{}, fmt.Errorf("runway %s not found", runwayID)
	}
	item.Barrier = barrier
	item.Revision++
	item.UpdatedAt = time.Now().UTC()
	if barrier.Incursion || barrier.Emergency {
		item.State = model.RunwayClosed
	}
	a.runways[runwayID] = item
	watchers := append([]func(model.Runway){}, a.watchers...)
	a.mu.Unlock()
	if a.journal != nil {
		event, err := model.NewEvent(runwayID, "runway", runwayID, "runway.barrier.changed", "", map[string]any{
			"barrier":  barrier,
			"reason":   reason,
			"revision": item.Revision,
		})
		if err != nil {
			return model.Runway{}, err
		}
		if _, err := a.journal.Append(event); err != nil {
			return model.Runway{}, err
		}
	}
	for _, watcher := range watchers {
		watcher(item)
	}
	return item, nil
}

func (a *Availability) Subscribe(watcher func(model.Runway)) {
	if watcher == nil {
		return
	}
	a.mu.Lock()
	a.watchers = append(a.watchers, watcher)
	a.mu.Unlock()
}

func (a *Availability) Restore(item model.Runway) error {
	item.ID = model.NormalizeRunwayID(item.ID)
	if err := model.ValidateRunwayID(item.ID); err != nil {
		return err
	}
	a.mu.Lock()
	a.runways[item.ID] = item
	a.mu.Unlock()
	return nil
}
