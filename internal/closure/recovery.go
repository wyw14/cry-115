package closure

import (
	"fmt"

	"runwayguard/internal/model"
)

type Recovery struct {
	coordinator *Coordinator
	handover    *Handover
}

func NewRecovery(coordinator *Coordinator, handover *Handover) *Recovery {
	return &Recovery{coordinator: coordinator, handover: handover}
}

func (r *Recovery) Restore(events []model.Event) error {
	if r.coordinator == nil || r.handover == nil {
		return fmt.Errorf("closure recovery dependencies are incomplete")
	}
	if err := r.handover.Restore(); err != nil {
		return err
	}
	latest := make(map[string]Cycle)
	for _, event := range events {
		if event.Aggregate != "closure" {
			continue
		}
		cycle, err := model.DecodePayload[Cycle](event)
		if err != nil {
			return err
		}
		latest[cycle.ID] = cycle
	}
	for _, cycle := range latest {
		lease, ok := r.handover.Lease(cycle.RunwayID, cycle.ID)
		if ok {
			cycle.OwnerID = lease.OwnerID
			cycle.OwnerEpoch = lease.Epoch
		}
		r.coordinator.Restore(cycle)
	}
	return nil
}
