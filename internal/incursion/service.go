package incursion

import (
	"fmt"

	"runwayguard/internal/model"
	"runwayguard/internal/runway"
)

type Service struct {
	receiver *Receiver
	clearer  *Clearer
	runways  *runway.Availability
}

func NewService(receiver *Receiver, clearer *Clearer, runways *runway.Availability) *Service {
	service := &Service{receiver: receiver, clearer: clearer, runways: runways}
	if receiver != nil {
		receiver.Subscribe(service.applyBarrier)
	}
	return service
}

func (s *Service) Detect(runwayID, sensorID string) (model.Incident, error) {
	return s.receiver.Detect(runwayID, sensorID)
}

func (s *Service) Clear(incidentID, gateID string) (model.Incident, error) {
	return s.clearer.Clear(incidentID, gateID, func(model.Incident) error { return nil })
}

func (s *Service) List() []model.Incident {
	return s.receiver.List()
}

func (s *Service) applyBarrier(incident model.Incident) {
	if s.runways == nil {
		return
	}
	item, ok := s.runways.Get(incident.RunwayID)
	if !ok {
		return
	}
	barrier := item.Barrier
	barrier.Incursion = incident.Active
	_, _ = s.runways.SetBarrier(incident.RunwayID, barrier, "incursion state changed")
}

func (s *Service) Validate() error {
	if s.receiver == nil || s.clearer == nil || s.runways == nil {
		return fmt.Errorf("incursion service dependencies are incomplete")
	}
	return nil
}
