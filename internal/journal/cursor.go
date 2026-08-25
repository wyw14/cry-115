package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"runwayguard/internal/model"
)

type Cursor struct {
	RunwayID string            `json:"runway_id"`
	Offsets  map[string]uint64 `json:"offsets"`
	SavedAt  time.Time         `json:"saved_at"`
}

type CursorStore struct {
	mu   sync.Mutex
	root string
}

func NewCursorStore(root string) (*CursorStore, error) {
	path := filepath.Join(root, "cursors")
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("create cursor directory: %w", err)
	}
	return &CursorStore{root: path}, nil
}

func (s *CursorStore) Save(cursor Cursor) error {
	cursor.RunwayID = model.NormalizeRunwayID(cursor.RunwayID)
	if cursor.RunwayID == "" {
		return fmt.Errorf("cursor runway is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cursor.SavedAt = time.Now().UTC()
	data, err := json.MarshalIndent(cursor, "", "  ")
	if err != nil {
		return fmt.Errorf("encode cursor: %w", err)
	}
	path := filepath.Join(s.root, cursor.RunwayID+".json")
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func (s *CursorStore) Load(runwayID string) (Cursor, error) {
	runwayID = model.NormalizeRunwayID(runwayID)
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.root, runwayID+".json"))
	if os.IsNotExist(err) {
		return Cursor{RunwayID: runwayID, Offsets: make(map[string]uint64)}, nil
	}
	if err != nil {
		return Cursor{}, fmt.Errorf("read cursor: %w", err)
	}
	var cursor Cursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return Cursor{}, fmt.Errorf("decode cursor: %w", err)
	}
	if cursor.Offsets == nil {
		cursor.Offsets = make(map[string]uint64)
	}
	return cursor, nil
}

func (s *CursorStore) Advance(runwayID string, offsets map[string]uint64) error {
	cursor, err := s.Load(runwayID)
	if err != nil {
		return err
	}
	for key, value := range offsets {
		if value > cursor.Offsets[key] {
			cursor.Offsets[key] = value
		}
	}
	return s.Save(cursor)
}
