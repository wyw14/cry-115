package clearance

import (
	"fmt"
	"time"

	"runwayguard/internal/model"
)

type InspectionDurability interface {
	Durable(runwayID, cycleID string) bool
}

type ReopenAuthority struct {
	inspections InspectionDurability
	permits     *Permits
}

func NewReopenAuthority(inspections InspectionDurability, permits *Permits) *ReopenAuthority {
	return &ReopenAuthority{inspections: inspections, permits: permits}
}

func (a *ReopenAuthority) Issue(runwayID, cycleID string, duration time.Duration) (model.Permit, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	if a.inspections == nil || !a.inspections.Durable(runwayID, cycleID) {
		return model.Permit{}, fmt.Errorf("reopen permit requires durable inspection snapshot")
	}
	expiresAt := time.Time{}
	if duration > 0 {
		expiresAt = time.Now().UTC().Add(duration)
	}
	return a.permits.Issue(runwayID, "reopen", expiresAt)
}
