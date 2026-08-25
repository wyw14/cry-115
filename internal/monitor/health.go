package monitor

import (
	"sync"
	"time"
)

type ComponentHealth struct {
	Name      string    `json:"name"`
	Healthy   bool      `json:"healthy"`
	Detail    string    `json:"detail"`
	CheckedAt time.Time `json:"checked_at"`
}

type Health struct {
	mu         sync.RWMutex
	startedAt  time.Time
	components map[string]ComponentHealth
}

func NewHealth() *Health {
	return &Health{startedAt: time.Now().UTC(), components: make(map[string]ComponentHealth)}
}

func (h *Health) Set(name string, healthy bool, detail string) {
	h.mu.Lock()
	h.components[name] = ComponentHealth{Name: name, Healthy: healthy, Detail: detail, CheckedAt: time.Now().UTC()}
	h.mu.Unlock()
}

func (h *Health) Snapshot() map[string]any {
	h.mu.RLock()
	defer h.mu.RUnlock()
	components := make([]ComponentHealth, 0, len(h.components))
	healthy := true
	for _, component := range h.components {
		components = append(components, component)
		if !component.Healthy {
			healthy = false
		}
	}
	return map[string]any{
		"status": func() string {
			if healthy {
				return "ok"
			}
			return "degraded"
		}(),
		"started_at":     h.startedAt,
		"uptime_seconds": int64(time.Since(h.startedAt).Seconds()),
		"components":     components,
	}
}

func (h *Health) Ready() bool {
	snapshot := h.Snapshot()
	return snapshot["status"] == "ok"
}
