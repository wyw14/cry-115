package app

import (
	"fmt"

	"runwayguard/internal/closure"
	"runwayguard/internal/journal"
	"runwayguard/internal/lighting"
	"runwayguard/internal/model"
)

type RecoveryReport struct {
	RunwayID      string `json:"runway_id"`
	EventsApplied int    `json:"events_applied"`
	Closures      bool   `json:"closures"`
	Lighting      bool   `json:"lighting"`
	CursorSaved   bool   `json:"cursor_saved"`
}

func (a *Application) RecoverRunway(runwayID string) (RecoveryReport, error) {
	if a.Journal == nil || a.Cursors == nil {
		return RecoveryReport{}, fmt.Errorf("recovery stores are not configured")
	}
	cursor, err := a.Cursors.Load(runwayID)
	if err != nil {
		return RecoveryReport{}, err
	}
	replay, err := journal.ReplayRunway(a.Journal, runwayID, cursor.Offsets)
	if err != nil {
		return RecoveryReport{}, err
	}
	closureRecovery := closure.NewRecovery(a.Closures, a.Handover)
	if err := closureRecovery.Restore(replay.Events); err != nil {
		return RecoveryReport{}, err
	}
	lightingRecovery := lighting.NewRecovery(a.Scenes, a.Faults)
	if err := lightingRecovery.RestoreScenes(replay.Events); err != nil {
		return RecoveryReport{}, err
	}
	if err := lightingRecovery.RestoreHealth(replay.Events); err != nil {
		return RecoveryReport{}, err
	}
	for _, event := range replay.Events {
		if event.Aggregate == "weather" {
			sample, err := model.DecodePayload[model.WeatherSample](event)
			if err != nil {
				return RecoveryReport{}, err
			}
			a.Weather.Restore(sample)
		}
		if event.Aggregate == "clearance" {
			permit, err := model.DecodePayload[model.Permit](event)
			if err != nil {
				return RecoveryReport{}, err
			}
			a.Permits.Restore(permit)
		}
	}
	eventCount, err := journal.FoldEvents(0, replay.Events, func(count int, event model.Event) (int, error) {
		return count + 1, nil
	})
	if err != nil {
		return RecoveryReport{}, err
	}
	if err := a.Cursors.Advance(runwayID, replay.LastSequence); err != nil {
		return RecoveryReport{}, err
	}
	return RecoveryReport{
		RunwayID:      replay.RunwayID,
		EventsApplied: eventCount,
		Closures:      true,
		Lighting:      true,
		CursorSaved:   true,
	}, nil
}

func (a *Application) RecoverAll() ([]RecoveryReport, error) {
	var reports []RecoveryReport
	for _, runwayID := range a.Catalog.IDs() {
		report, err := a.RecoverRunway(runwayID)
		if err != nil {
			return nil, err
		}
		reports = append(reports, report)
	}
	return reports, nil
}
