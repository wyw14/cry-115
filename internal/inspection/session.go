package inspection

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Session struct {
	ID          string                              `json:"id"`
	RunwayID    string                              `json:"runway_id"`
	CycleID     string                              `json:"cycle_id"`
	Zones       []string                            `json:"zones"`
	Evidence    map[string]model.InspectionEvidence `json:"evidence"`
	StartedAt   time.Time                           `json:"started_at"`
	CompletedAt time.Time                           `json:"completed_at,omitempty"`
}

type Sessions struct {
	mu       sync.RWMutex
	items    map[string]Session
	journal  *journal.Store
	watchers []func(Session)
}

func NewSessions(store *journal.Store) *Sessions {
	return &Sessions{items: make(map[string]Session), journal: store}
}

func (s *Sessions) Start(runwayID, cycleID string, zones []string) (Session, error) {
	if runwayID == "" || cycleID == "" || len(zones) == 0 {
		return Session{}, fmt.Errorf("inspection session identity is incomplete")
	}
	unique := make(map[string]bool)
	cleanZones := make([]string, 0, len(zones))
	for _, zone := range zones {
		if zone == "" || unique[zone] {
			continue
		}
		unique[zone] = true
		cleanZones = append(cleanZones, zone)
	}
	if len(cleanZones) == 0 {
		return Session{}, fmt.Errorf("inspection zones are empty")
	}
	sort.Strings(cleanZones)
	session := Session{
		ID:        uuid.NewString(),
		RunwayID:  model.NormalizeRunwayID(runwayID),
		CycleID:   cycleID,
		Zones:     cleanZones,
		Evidence:  make(map[string]model.InspectionEvidence),
		StartedAt: time.Now().UTC(),
	}
	s.mu.Lock()
	s.items[session.ID] = session
	watchers := append([]func(Session){}, s.watchers...)
	s.mu.Unlock()
	if err := s.record(session, "inspection.session.started"); err != nil {
		return Session{}, err
	}
	for _, watcher := range watchers {
		watcher(cloneSession(session))
	}
	return cloneSession(session), nil
}

func (s *Sessions) Record(sessionID, zone, result, inspector string, observedAt time.Time) (Session, error) {
	s.mu.Lock()
	session, ok := s.items[sessionID]
	if !ok {
		s.mu.Unlock()
		return Session{}, fmt.Errorf("inspection session %s not found", sessionID)
	}
	if session.CompletedAt.IsZero() == false {
		s.mu.Unlock()
		return Session{}, fmt.Errorf("inspection session is complete")
	}
	if !contains(session.Zones, zone) {
		s.mu.Unlock()
		return Session{}, fmt.Errorf("inspection zone %s is not assigned", zone)
	}
	if observedAt.IsZero() {
		observedAt = time.Now().UTC()
	}
	evidence := model.InspectionEvidence{
		EvidenceID: uuid.NewString(),
		RunwayID:   session.RunwayID,
		CycleID:    session.CycleID,
		Zone:       zone,
		Result:     result,
		Inspector:  inspector,
		ObservedAt: observedAt.UTC(),
	}
	session.Evidence[zone] = evidence
	if len(session.Evidence) == len(session.Zones) {
		session.CompletedAt = time.Now().UTC()
	}
	s.items[sessionID] = session
	watchers := append([]func(Session){}, s.watchers...)
	s.mu.Unlock()
	if err := s.record(session, "inspection.evidence.recorded"); err != nil {
		return Session{}, err
	}
	for _, watcher := range watchers {
		watcher(cloneSession(session))
	}
	return cloneSession(session), nil
}

func (s *Sessions) Get(sessionID string) (Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.items[sessionID]
	return cloneSession(session), ok
}

func (s *Sessions) Complete(runwayID, cycleID string) (Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, session := range s.items {
		if session.RunwayID == model.NormalizeRunwayID(runwayID) && session.CycleID == cycleID && !session.CompletedAt.IsZero() {
			for _, evidence := range session.Evidence {
				if evidence.Result != "clear" {
					return Session{}, false
				}
			}
			return cloneSession(session), true
		}
	}
	return Session{}, false
}

func (s *Sessions) List() []Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Session, 0, len(s.items))
	for _, session := range s.items {
		items = append(items, cloneSession(session))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].StartedAt.After(items[j].StartedAt) })
	return items
}

func (s *Sessions) Subscribe(watcher func(Session)) {
	if watcher == nil {
		return
	}
	s.mu.Lock()
	s.watchers = append(s.watchers, watcher)
	s.mu.Unlock()
}

func (s *Sessions) record(session Session, kind string) error {
	if s.journal == nil {
		return nil
	}
	event, err := model.NewEvent(session.RunwayID, "inspection", session.ID, kind, session.CycleID, session)
	if err != nil {
		return err
	}
	_, err = s.journal.Append(event)
	return err
}

func cloneSession(session Session) Session {
	session.Zones = model.CloneStrings(session.Zones)
	copyEvidence := make(map[string]model.InspectionEvidence, len(session.Evidence))
	for zone, evidence := range session.Evidence {
		copyEvidence[zone] = evidence
	}
	session.Evidence = copyEvidence
	return session
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
