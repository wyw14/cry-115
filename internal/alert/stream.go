package alert

import (
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Alert struct {
	ID        string    `json:"id"`
	RunwayID  string    `json:"runway_id"`
	Severity  string    `json:"severity"`
	Source    string    `json:"source"`
	Message   string    `json:"message"`
	Active    bool      `json:"active"`
	RaisedAt  time.Time `json:"raised_at"`
	ClearedAt time.Time `json:"cleared_at,omitempty"`
}

type Stream struct {
	mu       sync.RWMutex
	alerts   map[string]Alert
	watchers []func(Alert)
}

func NewStream() *Stream {
	return &Stream{alerts: make(map[string]Alert)}
}

func (s *Stream) Raise(runwayID, severity, source, message string) Alert {
	alert := Alert{
		ID:       uuid.NewString(),
		RunwayID: runwayID,
		Severity: severity,
		Source:   source,
		Message:  message,
		Active:   true,
		RaisedAt: time.Now().UTC(),
	}
	s.mu.Lock()
	s.alerts[alert.ID] = alert
	watchers := append([]func(Alert){}, s.watchers...)
	s.mu.Unlock()
	for _, watcher := range watchers {
		watcher(alert)
	}
	return alert
}

func (s *Stream) Clear(alertID string) (Alert, bool) {
	s.mu.Lock()
	alert, ok := s.alerts[alertID]
	if !ok {
		s.mu.Unlock()
		return Alert{}, false
	}
	alert.Active = false
	alert.ClearedAt = time.Now().UTC()
	s.alerts[alertID] = alert
	watchers := append([]func(Alert){}, s.watchers...)
	s.mu.Unlock()
	for _, watcher := range watchers {
		watcher(alert)
	}
	return alert, true
}

func (s *Stream) List(activeOnly bool) []Alert {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var items []Alert
	for _, alert := range s.alerts {
		if !activeOnly || alert.Active {
			items = append(items, alert)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].RaisedAt.After(items[j].RaisedAt) })
	return items
}

func (s *Stream) Subscribe(watcher func(Alert)) {
	if watcher == nil {
		return
	}
	s.mu.Lock()
	s.watchers = append(s.watchers, watcher)
	s.mu.Unlock()
}
