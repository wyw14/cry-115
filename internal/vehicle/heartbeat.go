package vehicle

import (
	"sort"
	"sync"
	"time"
)

type HeartbeatStatus struct {
	SessionID string        `json:"session_id"`
	LastSeen  time.Time     `json:"last_seen"`
	Age       time.Duration `json:"age"`
	Expired   bool          `json:"expired"`
}

type Heartbeats struct {
	mu      sync.RWMutex
	timeout time.Duration
	seen    map[string]time.Time
}

func NewHeartbeats(timeout time.Duration) *Heartbeats {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Heartbeats{timeout: timeout, seen: make(map[string]time.Time)}
}

func (h *Heartbeats) Observe(sessionID string, at time.Time) {
	if sessionID == "" {
		return
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	h.mu.Lock()
	if previous, ok := h.seen[sessionID]; !ok || at.After(previous) {
		h.seen[sessionID] = at.UTC()
	}
	h.mu.Unlock()
}

func (h *Heartbeats) Status(now time.Time) []HeartbeatStatus {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	items := make([]HeartbeatStatus, 0, len(h.seen))
	for sessionID, lastSeen := range h.seen {
		age := now.Sub(lastSeen)
		items = append(items, HeartbeatStatus{
			SessionID: sessionID,
			LastSeen:  lastSeen,
			Age:       age,
			Expired:   age > h.timeout,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].SessionID < items[j].SessionID })
	return items
}

func (h *Heartbeats) Expired(now time.Time) []string {
	var result []string
	for _, item := range h.Status(now) {
		if item.Expired {
			result = append(result, item.SessionID)
		}
	}
	return result
}
