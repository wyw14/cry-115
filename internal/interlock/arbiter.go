package interlock

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type Fact struct {
	RunwayID  string    `json:"runway_id"`
	Source    string    `json:"source"`
	Key       string    `json:"key"`
	Safe      bool      `json:"safe"`
	Revision  uint64    `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Decision struct {
	RunwayID string    `json:"runway_id"`
	Allowed  bool      `json:"allowed"`
	Reasons  []string  `json:"reasons"`
	Revision uint64    `json:"revision"`
	MadeAt   time.Time `json:"made_at"`
}

type Arbiter struct {
	mu       sync.RWMutex
	facts    map[string]map[string]Fact
	revision map[string]uint64
	watchers []func(Decision)
}

func NewArbiter() *Arbiter {
	return &Arbiter{facts: make(map[string]map[string]Fact), revision: make(map[string]uint64)}
}

func factKey(source, key string) string {
	return source + ":" + key
}

func (a *Arbiter) Submit(fact Fact) (Decision, error) {
	if fact.RunwayID == "" || fact.Source == "" || fact.Key == "" {
		return Decision{}, fmt.Errorf("interlock fact identity is incomplete")
	}
	a.mu.Lock()
	items := a.facts[fact.RunwayID]
	if items == nil {
		items = make(map[string]Fact)
		a.facts[fact.RunwayID] = items
	}
	a.revision[fact.RunwayID]++
	fact.Revision = a.revision[fact.RunwayID]
	fact.UpdatedAt = time.Now().UTC()
	items[factKey(fact.Source, fact.Key)] = fact
	decision := a.decideLocked(fact.RunwayID)
	watchers := append([]func(Decision){}, a.watchers...)
	a.mu.Unlock()
	for _, watcher := range watchers {
		watcher(decision)
	}
	return decision, nil
}

func (a *Arbiter) Decision(runwayID string) Decision {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.decideLocked(runwayID)
}

func (a *Arbiter) Facts(runwayID string) []Fact {
	a.mu.RLock()
	defer a.mu.RUnlock()
	items := make([]Fact, 0, len(a.facts[runwayID]))
	for _, fact := range a.facts[runwayID] {
		items = append(items, fact)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Source == items[j].Source {
			return items[i].Key < items[j].Key
		}
		return items[i].Source < items[j].Source
	})
	return items
}

func (a *Arbiter) Subscribe(watcher func(Decision)) {
	if watcher == nil {
		return
	}
	a.mu.Lock()
	a.watchers = append(a.watchers, watcher)
	a.mu.Unlock()
}

func (a *Arbiter) decideLocked(runwayID string) Decision {
	decision := Decision{RunwayID: runwayID, Allowed: true, Revision: a.revision[runwayID], MadeAt: time.Now().UTC()}
	for _, fact := range a.facts[runwayID] {
		if !fact.Safe {
			decision.Allowed = false
			decision.Reasons = append(decision.Reasons, fact.Source+":"+fact.Key)
		}
	}
	sort.Strings(decision.Reasons)
	return decision
}
