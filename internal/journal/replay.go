package journal

import (
	"fmt"
	"sort"

	"runwayguard/internal/model"
)

type ReplayResult struct {
	RunwayID     string            `json:"runway_id"`
	Events       []model.Event     `json:"events"`
	LastSequence map[string]uint64 `json:"last_sequence"`
}

func ReplayRunway(store *Store, runwayID string, after map[string]uint64) (ReplayResult, error) {
	if store == nil {
		return ReplayResult{}, fmt.Errorf("journal store is required")
	}
	events, err := store.Events(runwayID)
	if err != nil {
		return ReplayResult{}, err
	}
	result := ReplayResult{
		RunwayID:     model.NormalizeRunwayID(runwayID),
		LastSequence: make(map[string]uint64),
	}
	for _, event := range events {
		key := model.EventKey(event)
		if event.Sequence <= after[key] {
			continue
		}
		result.Events = append(result.Events, event)
		if event.Sequence > result.LastSequence[key] {
			result.LastSequence[key] = event.Sequence
		}
	}
	sort.SliceStable(result.Events, func(i, j int) bool {
		if result.Events[i].OccurredAt.Equal(result.Events[j].OccurredAt) {
			return result.Events[i].ID < result.Events[j].ID
		}
		return result.Events[i].OccurredAt.Before(result.Events[j].OccurredAt)
	})
	return result, nil
}

func FoldEvents[T any](initial T, events []model.Event, apply func(T, model.Event) (T, error)) (T, error) {
	state := initial
	for _, event := range events {
		var err error
		state, err = apply(state, event)
		if err != nil {
			return state, fmt.Errorf("apply event %s: %w", event.ID, err)
		}
	}
	return state, nil
}
