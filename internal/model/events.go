package model

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	ID            string          `json:"id"`
	RunwayID      string          `json:"runway_id"`
	Aggregate     string          `json:"aggregate"`
	AggregateID   string          `json:"aggregate_id"`
	Kind          string          `json:"kind"`
	CorrelationID string          `json:"correlation_id"`
	Sequence      uint64          `json:"sequence"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Payload       json.RawMessage `json:"payload"`
}

func NewEvent(runwayID, aggregate, aggregateID, kind, correlationID string, payload any) (Event, error) {
	runwayID = NormalizeRunwayID(runwayID)
	if runwayID == "" || aggregate == "" || aggregateID == "" || kind == "" {
		return Event{}, fmt.Errorf("event identity is incomplete")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("encode event payload: %w", err)
	}
	if correlationID == "" {
		correlationID = uuid.NewString()
	}
	return Event{
		ID:            uuid.NewString(),
		RunwayID:      runwayID,
		Aggregate:     aggregate,
		AggregateID:   aggregateID,
		Kind:          kind,
		CorrelationID: correlationID,
		OccurredAt:    time.Now().UTC(),
		Payload:       data,
	}, nil
}

func DecodePayload[T any](event Event) (T, error) {
	var value T
	if len(event.Payload) == 0 {
		return value, fmt.Errorf("event payload is empty")
	}
	if err := json.Unmarshal(event.Payload, &value); err != nil {
		return value, fmt.Errorf("decode %s payload: %w", event.Kind, err)
	}
	return value, nil
}

func EventKey(event Event) string {
	return event.RunwayID + ":" + event.Aggregate + ":" + event.AggregateID
}
