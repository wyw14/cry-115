package inspection_test

import (
	"os"
	"path/filepath"
	"testing"

	"runwayguard/internal/clearance"
	"runwayguard/internal/inspection"
	"runwayguard/internal/journal"
)

func TestReopenPermitRequiresDurableInspectionSnapshot(t *testing.T) {
	root := t.TempDir()
	store, err := journal.NewSnapshotStore(root)
	if err != nil {
		t.Fatal(err)
	}
	snapshotter := inspection.NewSnapshotter(store)
	service := inspection.NewService(inspection.NewSessions(nil), snapshotter)
	authority := clearance.NewReopenAuthority(snapshotter, clearance.NewPermits(nil))
	session, err := service.Start("18", "cycle-18", []string{"north"})
	if err != nil {
		t.Fatal(err)
	}
	snapshotPath := filepath.Join(root, "snapshots")
	if err := os.Remove(snapshotPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapshotPath, []byte("blocked"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Record(session.ID, "north", "clear", "inspector-a"); err == nil {
		t.Fatal("inspection snapshot failure was not reported")
	}
	if _, err := authority.Issue("18", "cycle-18", 0); err == nil {
		t.Fatal("reopen permit was issued without a durable inspection snapshot")
	}
}
