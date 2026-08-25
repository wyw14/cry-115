package interlock

import (
	"fmt"

	"runwayguard/internal/clearance"
	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
)

type Service struct {
	arbiter   *Arbiter
	clearance *clearance.Service
}

func NewService(arbiter *Arbiter, clearanceService *clearance.Service, faults *lighting.FaultHandler) *Service {
	service := &Service{arbiter: arbiter, clearance: clearanceService}
	if faults != nil {
		faults.Subscribe(service.OnCircuitHealth)
	}
	if arbiter != nil {
		arbiter.Subscribe(service.apply)
	}
	return service
}

func (s *Service) OnCircuitHealth(health model.CircuitHealth) {
	if s.arbiter == nil {
		return
	}
	_, _ = s.arbiter.Submit(Fact{
		RunwayID: health.RunwayID,
		Source:   "lighting",
		Key:      health.Circuit,
		Safe:     health.Healthy,
	})
}

func (s *Service) Submit(runwayID, source, key string, safe bool) (Decision, error) {
	if s.arbiter == nil {
		return Decision{}, fmt.Errorf("interlock arbiter is not configured")
	}
	return s.arbiter.Submit(Fact{RunwayID: runwayID, Source: source, Key: key, Safe: safe})
}

func (s *Service) Decision(runwayID string) Decision {
	if s.arbiter == nil {
		return Decision{RunwayID: runwayID}
	}
	return s.arbiter.Decision(runwayID)
}

func (s *Service) apply(decision Decision) {
	if s.clearance == nil {
		return
	}
	if decision.Allowed {
		s.clearance.Unblock(decision.RunwayID)
	} else {
		s.clearance.Block(decision.RunwayID, "interlock unsafe")
	}
}
