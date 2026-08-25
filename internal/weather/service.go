package weather

import (
	"fmt"
	"sync"
	"time"

	"runwayguard/internal/model"
	"runwayguard/internal/runway"
)

type Service struct {
	mu        sync.RWMutex
	windows   *Windows
	runways   *runway.Availability
	threshold int
	decisions map[string]Decision
}

type Decision struct {
	RunwayID string    `json:"runway_id"`
	Revision uint64    `json:"revision"`
	Allowed  bool      `json:"allowed"`
	Reason   string    `json:"reason"`
	MadeAt   time.Time `json:"made_at"`
}

func NewService(windows *Windows, runways *runway.Availability, threshold int) *Service {
	service := &Service{
		windows:   windows,
		runways:   runways,
		threshold: threshold,
		decisions: make(map[string]Decision),
	}
	if windows != nil {
		windows.Subscribe(service.apply)
	}
	return service
}

func (s *Service) apply(sample model.WeatherSample) {
	allowed := sample.Crosswind <= s.threshold
	reason := "crosswind within limit"
	if !allowed {
		reason = "crosswind exceeds limit"
	}
	decision := Decision{
		RunwayID: sample.RunwayID,
		Revision: sample.Revision,
		Allowed:  allowed,
		Reason:   reason,
		MadeAt:   time.Now().UTC(),
	}
	s.mu.Lock()
	s.decisions[sample.RunwayID] = decision
	s.mu.Unlock()
	if s.runways == nil {
		return
	}
	item, ok := s.runways.Get(sample.RunwayID)
	if !ok {
		return
	}
	if !allowed && item.State == model.RunwayOpen {
		_, _ = s.runways.Transition(sample.RunwayID, model.RunwayRestricted, reason)
	}
	if allowed && item.State == model.RunwayRestricted {
		_, _ = s.runways.Transition(sample.RunwayID, model.RunwayOpen, reason)
	}
}

func (s *Service) Evaluate(runwayID string) (Decision, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	sample, ok := s.windows.Current(runwayID)
	if !ok {
		return Decision{}, fmt.Errorf("no current weather window for runway %s", runwayID)
	}
	s.mu.RLock()
	decision, exists := s.decisions[runwayID]
	s.mu.RUnlock()
	if !exists || decision.Revision != sample.Revision {
		s.apply(sample)
		s.mu.RLock()
		decision = s.decisions[runwayID]
		s.mu.RUnlock()
	}
	return decision, nil
}

func (s *Service) Threshold() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.threshold
}

func (s *Service) SetThreshold(value int) {
	s.mu.Lock()
	s.threshold = value
	s.mu.Unlock()
	for _, sample := range s.windows.List() {
		s.apply(sample)
	}
}
