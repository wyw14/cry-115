package lighting

import (
	"fmt"

	"runwayguard/internal/model"
)

type Recovery struct {
	scenes *Scenes
	faults *FaultHandler
}

func NewRecovery(scenes *Scenes, faults *FaultHandler) *Recovery {
	return &Recovery{scenes: scenes, faults: faults}
}

func (r *Recovery) RestoreScenes(events []model.Event) error {
	if r.scenes == nil {
		return fmt.Errorf("lighting scenes are not configured")
	}
	for _, event := range events {
		if event.Aggregate != "lighting" {
			continue
		}
		scene, err := model.DecodePayload[model.LightingScene](event)
		if err != nil {
			return err
		}
		if err := r.scenes.Restore(scene); err != nil {
			return err
		}
	}
	return nil
}

func (r *Recovery) RestoreHealth(events []model.Event) error {
	if r.faults == nil {
		return fmt.Errorf("lighting fault handler is not configured")
	}
	for _, event := range events {
		if event.Aggregate != "lighting-health" {
			continue
		}
		health, err := model.DecodePayload[model.CircuitHealth](event)
		if err != nil {
			return err
		}
		if _, err := r.faults.Report(health.RunwayID, health.Circuit, health.Healthy, health.Reason); err != nil {
			return err
		}
	}
	return nil
}
