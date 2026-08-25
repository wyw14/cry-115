package clearance

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Permits struct {
	mu       sync.RWMutex
	items    map[string]model.Permit
	byRunway map[string][]string
	journal  *journal.Store
	watchers []func(model.Permit)
}

func NewPermits(store *journal.Store) *Permits {
	return &Permits{items: make(map[string]model.Permit), byRunway: make(map[string][]string), journal: store}
}

func (p *Permits) Issue(runwayID, kind string, expiresAt time.Time) (model.Permit, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	if runwayID == "" || kind == "" {
		return model.Permit{}, fmt.Errorf("permit identity is incomplete")
	}
	permit := model.Permit{
		ID:        uuid.NewString(),
		RunwayID:  runwayID,
		Kind:      kind,
		Active:    true,
		IssuedAt:  time.Now().UTC(),
		ExpiresAt: expiresAt.UTC(),
	}
	p.mu.Lock()
	p.items[permit.ID] = permit
	p.byRunway[runwayID] = append(p.byRunway[runwayID], permit.ID)
	watchers := append([]func(model.Permit){}, p.watchers...)
	p.mu.Unlock()
	if err := p.record(permit, "clearance.permit.issued"); err != nil {
		return model.Permit{}, err
	}
	for _, watcher := range watchers {
		watcher(permit)
	}
	return permit, nil
}

func (p *Permits) Revoke(permitID, reason string) (model.Permit, error) {
	p.mu.Lock()
	permit, ok := p.items[permitID]
	if !ok {
		p.mu.Unlock()
		return model.Permit{}, fmt.Errorf("permit %s not found", permitID)
	}
	if !permit.Active {
		p.mu.Unlock()
		return permit, nil
	}
	permit.Active = false
	permit.Reason = reason
	p.items[permitID] = permit
	watchers := append([]func(model.Permit){}, p.watchers...)
	p.mu.Unlock()
	if err := p.record(permit, "clearance.permit.revoked"); err != nil {
		return model.Permit{}, err
	}
	for _, watcher := range watchers {
		watcher(permit)
	}
	return permit, nil
}

func (p *Permits) RevokeRunway(runwayID, reason string) ([]model.Permit, error) {
	if reason == "" {
		return nil, nil
	}
	p.mu.RLock()
	ids := append([]string{}, p.byRunway[model.NormalizeRunwayID(runwayID)]...)
	p.mu.RUnlock()
	var revoked []model.Permit
	for _, id := range ids {
		permit, err := p.Revoke(id, reason)
		if err != nil {
			return nil, err
		}
		if !permit.Active {
			revoked = append(revoked, permit)
		}
	}
	return revoked, nil
}

func (p *Permits) Active(runwayID string, now time.Time) []model.Permit {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	var result []model.Permit
	for _, id := range p.byRunway[model.NormalizeRunwayID(runwayID)] {
		permit := p.items[id]
		if permit.Active && (permit.ExpiresAt.IsZero() || permit.ExpiresAt.After(now)) {
			result = append(result, permit)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].IssuedAt.Before(result[j].IssuedAt) })
	return result
}

func (p *Permits) Get(permitID string) (model.Permit, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	permit, ok := p.items[permitID]
	return permit, ok
}

func (p *Permits) Subscribe(watcher func(model.Permit)) {
	if watcher == nil {
		return
	}
	p.mu.Lock()
	p.watchers = append(p.watchers, watcher)
	p.mu.Unlock()
}

func (p *Permits) Restore(permit model.Permit) {
	p.mu.Lock()
	if _, exists := p.items[permit.ID]; !exists {
		p.byRunway[permit.RunwayID] = append(p.byRunway[permit.RunwayID], permit.ID)
	}
	p.items[permit.ID] = permit
	p.mu.Unlock()
}

func (p *Permits) record(permit model.Permit, kind string) error {
	if p.journal == nil {
		return nil
	}
	event, err := model.NewEvent(permit.RunwayID, "clearance", permit.ID, kind, permit.ID, permit)
	if err != nil {
		return err
	}
	_, err = p.journal.Append(event)
	return err
}
