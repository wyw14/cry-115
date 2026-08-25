package monitor

import (
	"sort"
	"sync"
	"time"

	"runwayguard/internal/model"
)

type EventFeed struct {
	mu     sync.RWMutex
	limit  int
	events []model.Event
}

func NewEventFeed(limit int) *EventFeed {
	if limit <= 0 {
		limit = 200
	}
	return &EventFeed{limit: limit}
}

func (f *EventFeed) Add(event model.Event) {
	f.mu.Lock()
	f.events = append(f.events, event)
	if len(f.events) > f.limit {
		copy(f.events, f.events[len(f.events)-f.limit:])
		f.events = f.events[:f.limit]
	}
	f.mu.Unlock()
}

func (f *EventFeed) Recent(runwayID string, since time.Time, limit int) []model.Event {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if limit <= 0 || limit > f.limit {
		limit = f.limit
	}
	var result []model.Event
	for _, event := range f.events {
		if runwayID != "" && event.RunwayID != model.NormalizeRunwayID(runwayID) {
			continue
		}
		if !since.IsZero() && event.OccurredAt.Before(since) {
			continue
		}
		result = append(result, event)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].OccurredAt.After(result[j].OccurredAt) })
	if len(result) > limit {
		result = result[:limit]
	}
	return result
}

func (f *EventFeed) Size() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return len(f.events)
}
