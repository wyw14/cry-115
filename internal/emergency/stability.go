package emergency

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type Confirmation struct {
	IsolationID string    `json:"isolation_id"`
	Source      string    `json:"source"`
	Stable      bool      `json:"stable"`
	ObservedAt  time.Time `json:"observed_at"`
}

type Stability struct {
	mu       sync.RWMutex
	required []string
	facts    map[string]map[string]Confirmation
}

func NewStability(required []string) *Stability {
	copyRequired := append([]string{}, required...)
	sort.Strings(copyRequired)
	return &Stability{required: copyRequired, facts: make(map[string]map[string]Confirmation)}
}

func (s *Stability) Confirm(isolationID, source string, stable bool) (bool, error) {
	if isolationID == "" || source == "" {
		return false, fmt.Errorf("stability confirmation identity is incomplete")
	}
	s.mu.Lock()
	items := s.facts[isolationID]
	if items == nil {
		items = make(map[string]Confirmation)
		s.facts[isolationID] = items
	}
	items[source] = Confirmation{IsolationID: isolationID, Source: source, Stable: stable, ObservedAt: time.Now().UTC()}
	complete := s.completeLocked(isolationID)
	s.mu.Unlock()
	return complete, nil
}

func (s *Stability) Complete(isolationID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.completeLocked(isolationID)
}

func (s *Stability) Missing(isolationID string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := s.facts[isolationID]
	var missing []string
	for _, required := range s.required {
		fact, ok := items[required]
		if !ok || !fact.Stable {
			missing = append(missing, required)
		}
	}
	return missing
}

func (s *Stability) completeLocked(isolationID string) bool {
	items := s.facts[isolationID]
	for _, required := range s.required {
		fact, ok := items[required]
		if !ok || !fact.Stable {
			return false
		}
	}
	return len(s.required) > 0
}
