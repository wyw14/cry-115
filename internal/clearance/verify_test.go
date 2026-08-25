package clearance_test

import (
	"testing"
	"time"

	"runwayguard/internal/clearance"
	"runwayguard/internal/journal"
)

func TestReopenWindowRecoveryPreservesDeadline(t *testing.T) {
	now := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	store, err := journal.NewSnapshotStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	windows := clearance.NewWindows(store)
	windows.SetClock(func() time.Time { return now })
	if _, err := windows.Open("18", 15*time.Minute); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Minute)
	recovered := clearance.NewWindows(store)
	recovered.SetClock(func() time.Time { return now })
	if err := recovered.Restore(); err != nil {
		t.Fatal(err)
	}
	remaining := recovered.Remaining("18")
	if remaining != 5*time.Minute {
		t.Fatalf("recovered remaining time is %s, expected 5m", remaining)
	}
}

