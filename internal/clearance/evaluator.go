package clearance

import (
	"fmt"
	"sync"
	"time"

	"runwayguard/internal/model"
	"runwayguard/internal/runway"
	"runwayguard/internal/weather"
)

type Eligibility struct {
	RunwayID        string    `json:"runway_id"`
	Allowed         bool      `json:"allowed"`
	Reason          string    `json:"reason"`
	WeatherRevision uint64    `json:"weather_revision"`
	EvaluatedAt     time.Time `json:"evaluated_at"`
}

type Evaluator struct {
	mu      sync.RWMutex
	runways *runway.Availability
	weather *weather.Windows
	limit   int
	cache   map[string]Eligibility
}

func NewEvaluator(runways *runway.Availability, windows *weather.Windows, limit int) *Evaluator {
	evaluator := &Evaluator{runways: runways, weather: windows, limit: limit, cache: make(map[string]Eligibility)}
	if windows != nil {
		windows.Subscribe(evaluator.OnWeather)
	}
	return evaluator
}

func (e *Evaluator) OnWeather(sample model.WeatherSample) {
	e.mu.Lock()
	delete(e.cache, sample.RunwayID)
	e.mu.Unlock()
}

func (e *Evaluator) Evaluate(runwayID string) (Eligibility, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	item, ok := e.runways.Get(runwayID)
	if !ok {
		return Eligibility{}, fmt.Errorf("runway %s not found", runwayID)
	}
	if !model.IsOperational(item.State) {
		return Eligibility{RunwayID: runwayID, Reason: "runway is not operational", EvaluatedAt: time.Now().UTC()}, nil
	}
	sample, ok := e.weather.Current(runwayID)
	if !ok {
		return Eligibility{RunwayID: runwayID, Reason: "current weather is unavailable", EvaluatedAt: time.Now().UTC()}, nil
	}
	e.mu.RLock()
	cached, exists := e.cache[runwayID]
	e.mu.RUnlock()
	if exists && cached.WeatherRevision == sample.Revision {
		return cached, nil
	}
	allowed := sample.Crosswind <= e.limit
	reason := "eligible"
	if !allowed {
		reason = "crosswind exceeds runway limit"
	}
	result := Eligibility{
		RunwayID:        runwayID,
		Allowed:         allowed,
		Reason:          reason,
		WeatherRevision: sample.Revision,
		EvaluatedAt:     time.Now().UTC(),
	}
	e.mu.Lock()
	e.cache[runwayID] = result
	e.mu.Unlock()
	return result, nil
}

func (e *Evaluator) Invalidate(runwayID string) {
	e.mu.Lock()
	delete(e.cache, model.NormalizeRunwayID(runwayID))
	e.mu.Unlock()
}
