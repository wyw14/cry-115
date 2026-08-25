package incursion

import (
	"fmt"

	"runwayguard/internal/alert"
	"runwayguard/internal/closure"
	"runwayguard/internal/model"
)

type Clearer struct {
	receiver *Receiver
	gate     *closure.Gate
	retry    *alert.Retry
}

func NewClearer(receiver *Receiver, gate *closure.Gate, retry *alert.Retry) *Clearer {
	return &Clearer{receiver: receiver, gate: gate, retry: retry}
}

func (c *Clearer) Clear(incidentID, gateID string, acknowledge func(model.Incident) error) (model.Incident, error) {
	incident, ok := c.receiver.Get(incidentID)
	if !ok {
		return model.Incident{}, fmt.Errorf("incident %s not found", incidentID)
	}
	attempt, err := c.retry.Begin(incident.ID, incident.AttemptID)
	if err != nil {
		return model.Incident{}, err
	}
	if attempt.Completed {
		return incident, nil
	}
	if _, _, err := c.gate.Execute(incident.ID, incident.AttemptID, gateID, "open"); err != nil {
		_, _ = c.retry.Fail(incident.ID, err)
		return model.Incident{}, err
	}
	if acknowledge != nil {
		if err := acknowledge(incident); err != nil {
			_, _ = c.retry.Fail(incident.ID, err)
			return model.Incident{}, err
		}
	}
	cleared, err := c.receiver.MarkCleared(incident.ID)
	if err != nil {
		_, _ = c.retry.Fail(incident.ID, err)
		return model.Incident{}, err
	}
	if _, err := c.retry.Complete(incident.ID); err != nil {
		return model.Incident{}, err
	}
	return cleared, nil
}

func (c *Clearer) Attempt(incidentID string) (alert.Attempt, bool) {
	return c.retry.Get(incidentID)
}

func (c *Clearer) GateOpenCount(incidentID string) int {
	return c.gate.Count(incidentID, "open")
}
