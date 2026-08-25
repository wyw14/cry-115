package weather

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Windows struct {
	mu       sync.RWMutex
	current  map[string]model.WeatherSample
	journal  *journal.Store
	watchers []func(model.WeatherSample)
	now      func() time.Time
}

func NewWindows(store *journal.Store) *Windows {
	return &Windows{current: make(map[string]model.WeatherSample), journal: store, now: time.Now}
}

func (w *Windows) Observe(runwayID string, crosswind int, ttl time.Duration) (model.WeatherSample, error) {
	if ttl <= 0 {
		return model.WeatherSample{}, fmt.Errorf("weather window ttl must be positive")
	}
	runwayID = model.NormalizeRunwayID(runwayID)
	now := w.now().UTC()
	w.mu.Lock()
	previous := w.current[runwayID]
	sample := model.WeatherSample{
		ID:         uuid.NewString(),
		RunwayID:   runwayID,
		Crosswind:  crosswind,
		Revision:   previous.Revision + 1,
		ObservedAt: now,
		ExpiresAt:  now.Add(ttl),
	}
	w.current[runwayID] = sample
	watchers := append([]func(model.WeatherSample){}, w.watchers...)
	w.mu.Unlock()
	if w.journal != nil {
		event, err := model.NewEvent(runwayID, "weather", runwayID, "weather.sample.observed", sample.ID, sample)
		if err != nil {
			return model.WeatherSample{}, err
		}
		if _, err := w.journal.Append(event); err != nil {
			return model.WeatherSample{}, err
		}
	}
	for _, watcher := range watchers {
		watcher(sample)
	}
	return sample, nil
}

func (w *Windows) Current(runwayID string) (model.WeatherSample, bool) {
	w.mu.RLock()
	sample, ok := w.current[model.NormalizeRunwayID(runwayID)]
	now := w.now().UTC()
	w.mu.RUnlock()
	if !ok || !sample.ExpiresAt.After(now) {
		return model.WeatherSample{}, false
	}
	return sample, true
}

func (w *Windows) List() []model.WeatherSample {
	w.mu.RLock()
	defer w.mu.RUnlock()
	items := make([]model.WeatherSample, 0, len(w.current))
	for _, sample := range w.current {
		items = append(items, sample)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].RunwayID < items[j].RunwayID })
	return items
}

func (w *Windows) Subscribe(watcher func(model.WeatherSample)) {
	if watcher == nil {
		return
	}
	w.mu.Lock()
	w.watchers = append(w.watchers, watcher)
	w.mu.Unlock()
}

func (w *Windows) SetClock(clock func() time.Time) {
	if clock == nil {
		return
	}
	w.mu.Lock()
	w.now = clock
	w.mu.Unlock()
}

func (w *Windows) Restore(sample model.WeatherSample) {
	w.mu.Lock()
	current := w.current[sample.RunwayID]
	if sample.Revision >= current.Revision {
		w.current[sample.RunwayID] = sample
	}
	w.mu.Unlock()
}
