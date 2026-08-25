package lighting_test

import (
	"testing"
	"time"

	"runwayguard/internal/clearance"
	"runwayguard/internal/lighting"
)

func TestCriticalLampFailureRevokesClearance(t *testing.T) {
	permits := clearance.NewPermits(nil)
	faults := lighting.NewFaultHandler(nil, []string{"entry"})
	_ = clearance.NewService(nil, permits, faults)
	permit, err := permits.Issue("05", "low-visibility", timeZero())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := faults.Report("05", "entry", false, "circuit open"); err != nil {
		t.Fatal(err)
	}
	current, ok := permits.Get(permit.ID)
	if !ok {
		t.Fatal("permit disappeared")
	}
	if current.Active {
		t.Fatal("critical lighting fault left the active clearance in service")
	}
	if len(permits.Active("05", current.IssuedAt)) != 0 {
		t.Fatal("revoked permit remained in active query")
	}
}

func timeZero() time.Time {
	return time.Time{}
}
