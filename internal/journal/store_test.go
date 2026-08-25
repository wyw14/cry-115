package journal

import (
	"testing"

	"runwayguard/internal/model"
)

func TestJournalSeparatesRunwaySequences(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, runwayID := range []string{"18", "05"} {
		event, err := model.NewEvent(runwayID, "runway", runwayID, "runway.created", "test", map[string]string{"state": "open"})
		if err != nil {
			t.Fatal(err)
		}
		stored, err := store.Append(event)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Sequence != 1 {
			t.Fatalf("runway %s first event sequence is %d", runwayID, stored.Sequence)
		}
	}
}
