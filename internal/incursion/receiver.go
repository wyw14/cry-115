package incursion

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Receiver struct {
	mu       sync.RWMutex
	items    map[string]model.Incident
	journal  *journal.Store
	watchers []func(model.Incident)
}

func NewReceiver(store *journal.Store) *Receiver {
	return &Receiver{items: make(map[string]model.Incident), journal: store}
}

func (r *Receiver) Detect(runwayID, sensorID string) (model.Incident, error) {
	if runwayID == "" || sensorID == "" {
		return model.Incident{}, fmt.Errorf("incursion identity is incomplete")
	}
	incident := model.Incident{
		ID:        uuid.NewString(),
		RunwayID:  model.NormalizeRunwayID(runwayID),
		SensorID:  sensorID,
		Active:    true,
		AttemptID: uuid.NewString(),
		OpenedAt:  time.Now().UTC(),
	}
	r.mu.Lock()
	r.items[incident.ID] = incident
	watchers := append([]func(model.Incident){}, r.watchers...)
	r.mu.Unlock()
	if err := r.record(incident, "incursion.detected"); err != nil {
		return model.Incident{}, err
	}
	for _, watcher := range watchers {
		watcher(incident)
	}
	return incident, nil
}

func (r *Receiver) MarkCleared(incidentID string) (model.Incident, error) {
	r.mu.Lock()
	incident, ok := r.items[incidentID]
	if !ok {
		r.mu.Unlock()
		return model.Incident{}, fmt.Errorf("incident %s not found", incidentID)
	}
	incident.Active = false
	incident.ClearedAt = time.Now().UTC()
	r.items[incidentID] = incident
	watchers := append([]func(model.Incident){}, r.watchers...)
	r.mu.Unlock()
	if err := r.record(incident, "incursion.cleared"); err != nil {
		return model.Incident{}, err
	}
	for _, watcher := range watchers {
		watcher(incident)
	}
	return incident, nil
}

func (r *Receiver) Get(incidentID string) (model.Incident, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	incident, ok := r.items[incidentID]
	return incident, ok
}

func (r *Receiver) List() []model.Incident {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.Incident, 0, len(r.items))
	for _, incident := range r.items {
		items = append(items, incident)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].OpenedAt.After(items[j].OpenedAt) })
	return items
}

func (r *Receiver) Subscribe(watcher func(model.Incident)) {
	if watcher == nil {
		return
	}
	r.mu.Lock()
	r.watchers = append(r.watchers, watcher)
	r.mu.Unlock()
}

func (r *Receiver) record(incident model.Incident, kind string) error {
	if r.journal == nil {
		return nil
	}
	event, err := model.NewEvent(incident.RunwayID, "incursion", incident.ID, kind, incident.AttemptID, incident)
	if err != nil {
		return err
	}
	_, err = r.journal.Append(event)
	return err
}
