package closure

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type GateAction struct {
	IncidentID string    `json:"incident_id"`
	AttemptID  string    `json:"attempt_id"`
	GateID     string    `json:"gate_id"`
	Action     string    `json:"action"`
	Completed  bool      `json:"completed"`
	ExecutedAt time.Time `json:"executed_at"`
}

type Gate struct {
	mu      sync.Mutex
	actions map[string]GateAction
	order   []string
}

func NewGate() *Gate {
	return &Gate{actions: make(map[string]GateAction)}
}

func gateActionKey(incidentID, attemptID, gateID, action string) string {
	return incidentID + ":" + attemptID + ":" + gateID + ":" + action
}

func (g *Gate) Execute(incidentID, attemptID, gateID, action string) (GateAction, bool, error) {
	if incidentID == "" || attemptID == "" || gateID == "" || (action != "open" && action != "close") {
		return GateAction{}, false, fmt.Errorf("invalid gate action")
	}
	key := gateActionKey(incidentID, attemptID, gateID, action)
	g.mu.Lock()
	defer g.mu.Unlock()
	if existing, ok := g.actions[key]; ok && existing.Completed {
		return existing, false, nil
	}
	actionRecord := GateAction{
		IncidentID: incidentID,
		AttemptID:  attemptID,
		GateID:     gateID,
		Action:     action,
		Completed:  true,
		ExecutedAt: time.Now().UTC(),
	}
	g.actions[key] = actionRecord
	g.order = append(g.order, key)
	return actionRecord, true, nil
}

func (g *Gate) History(incidentID string) []GateAction {
	g.mu.Lock()
	defer g.mu.Unlock()
	var result []GateAction
	for _, key := range g.order {
		action := g.actions[key]
		if incidentID == "" || action.IncidentID == incidentID {
			result = append(result, action)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].ExecutedAt.Before(result[j].ExecutedAt) })
	return result
}

func (g *Gate) Count(incidentID, action string) int {
	count := 0
	for _, record := range g.History(incidentID) {
		if record.Action == action && record.Completed {
			count++
		}
	}
	return count
}
