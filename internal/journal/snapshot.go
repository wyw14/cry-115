package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type ClosureSnapshot struct {
	RunwayID   string   `json:"runway_id"`
	CycleID    string   `json:"cycle_id"`
	State      string   `json:"state"`
	OwnerID    string   `json:"owner_id"`
	OwnerEpoch uint64   `json:"owner_epoch"`
	Operators  []string `json:"operators"`
}

type WindowSnapshot struct {
	RunwayID string        `json:"runway_id"`
	Active   bool          `json:"active"`
	Duration time.Duration `json:"duration"`
	Deadline time.Time     `json:"deadline"`
}

type InspectionSnapshot struct {
	RunwayID string            `json:"runway_id"`
	CycleID  string            `json:"cycle_id"`
	Zones    map[string]string `json:"zones"`
	SealedAt time.Time         `json:"sealed_at"`
}

type Snapshot struct {
	Version     int                           `json:"version"`
	WrittenAt   time.Time                     `json:"written_at"`
	Closures    map[string]ClosureSnapshot    `json:"closures"`
	Windows     map[string]WindowSnapshot     `json:"windows"`
	Inspections map[string]InspectionSnapshot `json:"inspections"`
}

type SnapshotStore struct {
	mu   sync.Mutex
	root string
}

func NewSnapshotStore(root string) (*SnapshotStore, error) {
	if root == "" {
		return nil, fmt.Errorf("snapshot root is required")
	}
	path := filepath.Join(root, "snapshots")
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot directory: %w", err)
	}
	return &SnapshotStore{root: path}, nil
}

func EmptySnapshot() Snapshot {
	return Snapshot{
		Version:     1,
		Closures:    make(map[string]ClosureSnapshot),
		Windows:     make(map[string]WindowSnapshot),
		Inspections: make(map[string]InspectionSnapshot),
	}
}

func (s *SnapshotStore) Save(name string, snapshot Snapshot) error {
	if err := validateSnapshotName(name); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot.WrittenAt = time.Now().UTC()
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encode snapshot: %w", err)
	}
	temporary := filepath.Join(s.root, name+".tmp")
	final := filepath.Join(s.root, name+".json")
	if err := os.WriteFile(temporary, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	if err := os.Rename(temporary, final); err != nil {
		return fmt.Errorf("commit snapshot: %w", err)
	}
	return nil
}

func (s *SnapshotStore) Load(name string) (Snapshot, error) {
	if err := validateSnapshotName(name); err != nil {
		return Snapshot{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.root, name+".json"))
	if os.IsNotExist(err) {
		return EmptySnapshot(), nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	if snapshot.Closures == nil {
		snapshot.Closures = make(map[string]ClosureSnapshot)
	}
	if snapshot.Windows == nil {
		snapshot.Windows = make(map[string]WindowSnapshot)
	}
	if snapshot.Inspections == nil {
		snapshot.Inspections = make(map[string]InspectionSnapshot)
	}
	return snapshot, nil
}

func validateSnapshotName(name string) error {
	if name == "" || strings.ContainsAny(name, `/\\`) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid snapshot name")
	}
	return nil
}
