package clearance

import (
	"fmt"
	"sync"
	"time"

	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
)

type Service struct {
	mu        sync.RWMutex
	evaluator *Evaluator
	permits   *Permits
	faults    *lighting.FaultHandler
	blocked   map[string]string
}

func NewService(evaluator *Evaluator, permits *Permits, faults *lighting.FaultHandler) *Service {
	service := &Service{evaluator: evaluator, permits: permits, faults: faults, blocked: make(map[string]string)}
	if faults != nil {
		faults.Subscribe(service.OnCircuitHealth)
	}
	return service
}

func (s *Service) Request(runwayID, kind string, duration time.Duration) (model.Permit, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	s.mu.RLock()
	blockedReason := s.blocked[runwayID]
	s.mu.RUnlock()
	if blockedReason != "" {
		return model.Permit{}, fmt.Errorf("runway is blocked: %s", blockedReason)
	}
	if s.faults != nil && !s.faults.RunwayHealthy(runwayID) {
		return model.Permit{}, fmt.Errorf("critical lighting circuit is unhealthy")
	}
	eligibility, err := s.evaluator.Evaluate(runwayID)
	if err != nil {
		return model.Permit{}, err
	}
	if !eligibility.Allowed {
		return model.Permit{}, fmt.Errorf("clearance denied: %s", eligibility.Reason)
	}
	expiresAt := time.Time{}
	if duration > 0 {
		expiresAt = time.Now().UTC().Add(duration)
	}
	return s.permits.Issue(runwayID, kind, expiresAt)
}

func (s *Service) OnCircuitHealth(health model.CircuitHealth) {
	if s.faults == nil || !s.faults.IsCritical(health.Circuit) {
		return
	}
	s.mu.Lock()
	if health.Healthy {
		delete(s.blocked, health.RunwayID)
	} else {
		s.blocked[health.RunwayID] = health.Reason
	}
	s.mu.Unlock()
	if !health.Healthy {
		_, _ = s.permits.RevokeRunway(health.RunwayID, "critical lighting failure: "+health.Reason)
	}
}

func (s *Service) Active(runwayID string) []model.Permit {
	return s.permits.Active(runwayID, time.Now().UTC())
}

func (s *Service) Block(runwayID, reason string) {
	s.mu.Lock()
	s.blocked[model.NormalizeRunwayID(runwayID)] = reason
	s.mu.Unlock()
	_, _ = s.permits.RevokeRunway(runwayID, reason)
}

func (s *Service) Unblock(runwayID string) {
	s.mu.Lock()
	delete(s.blocked, model.NormalizeRunwayID(runwayID))
	s.mu.Unlock()
}

func (s *Service) BlockedReason(runwayID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.blocked[model.NormalizeRunwayID(runwayID)]
}
