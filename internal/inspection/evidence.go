package inspection

import (
	"fmt"
	"sort"
	"time"

	"runwayguard/internal/model"
)

type Coverage struct {
	RunwayID string   `json:"runway_id"`
	CycleID  string   `json:"cycle_id"`
	Required []string `json:"required"`
	Clear    []string `json:"clear"`
	Missing  []string `json:"missing"`
	Unsafe   []string `json:"unsafe"`
	Complete bool     `json:"complete"`
}

func EvaluateCoverage(session Session) Coverage {
	coverage := Coverage{
		RunwayID: session.RunwayID,
		CycleID:  session.CycleID,
		Required: model.CloneStrings(session.Zones),
	}
	for _, zone := range session.Zones {
		evidence, ok := session.Evidence[zone]
		if !ok {
			coverage.Missing = append(coverage.Missing, zone)
			continue
		}
		if evidence.Result == "clear" {
			coverage.Clear = append(coverage.Clear, zone)
		} else {
			coverage.Unsafe = append(coverage.Unsafe, zone)
		}
	}
	sort.Strings(coverage.Required)
	sort.Strings(coverage.Clear)
	sort.Strings(coverage.Missing)
	sort.Strings(coverage.Unsafe)
	coverage.Complete = len(coverage.Missing) == 0 && len(coverage.Unsafe) == 0 && !session.CompletedAt.IsZero()
	return coverage
}

func ValidateEvidence(evidence model.InspectionEvidence, now time.Time, maximumAge time.Duration) error {
	if evidence.EvidenceID == "" || evidence.RunwayID == "" || evidence.CycleID == "" || evidence.Zone == "" {
		return fmt.Errorf("inspection evidence identity is incomplete")
	}
	if evidence.Result != "clear" && evidence.Result != "unsafe" {
		return fmt.Errorf("inspection result must be clear or unsafe")
	}
	if evidence.Inspector == "" {
		return fmt.Errorf("inspection evidence requires an inspector")
	}
	if evidence.ObservedAt.IsZero() || evidence.ObservedAt.After(now.Add(time.Minute)) {
		return fmt.Errorf("inspection timestamp is invalid")
	}
	if maximumAge > 0 && now.Sub(evidence.ObservedAt) > maximumAge {
		return fmt.Errorf("inspection evidence is stale")
	}
	return nil
}

func EvidenceIDs(session Session) []string {
	ids := make([]string, 0, len(session.Evidence))
	for _, evidence := range session.Evidence {
		ids = append(ids, evidence.EvidenceID)
	}
	sort.Strings(ids)
	return ids
}
