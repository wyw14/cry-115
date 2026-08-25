package journal

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"runwayguard/internal/model"
)

type Store struct {
	mu          sync.Mutex
	root        string
	sequences   map[string]uint64
	subscribers []func(model.Event)
}

func NewStore(root string) (*Store, error) {
	if root == "" {
		return nil, fmt.Errorf("journal root is required")
	}
	if err := os.MkdirAll(filepath.Join(root, "events"), 0o755); err != nil {
		return nil, fmt.Errorf("create journal directory: %w", err)
	}
	store := &Store{root: root, sequences: make(map[string]uint64)}
	if err := store.loadSequences(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) Subscribe(subscriber func(model.Event)) {
	if subscriber == nil {
		return
	}
	s.mu.Lock()
	s.subscribers = append(s.subscribers, subscriber)
	s.mu.Unlock()
}

func (s *Store) Append(event model.Event) (model.Event, error) {
	s.mu.Lock()
	key := model.EventKey(event)
	s.sequences[key]++
	event.Sequence = s.sequences[key]
	path := s.eventPath(event.RunwayID)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		s.mu.Unlock()
		return model.Event{}, fmt.Errorf("open journal: %w", err)
	}
	data, err := json.Marshal(event)
	if err == nil {
		_, err = file.Write(append(data, '\n'))
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	subscribers := append([]func(model.Event){}, s.subscribers...)
	s.mu.Unlock()
	if err != nil {
		return model.Event{}, fmt.Errorf("append journal: %w", err)
	}
	for _, subscriber := range subscribers {
		subscriber(event)
	}
	return event, nil
}

func (s *Store) Events(runwayID string) ([]model.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.eventPath(model.NormalizeRunwayID(runwayID))
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return []model.Event{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open journal for read: %w", err)
	}
	defer file.Close()
	var events []model.Event
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024), 1024*1024)
	for scanner.Scan() {
		var event model.Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return nil, fmt.Errorf("decode journal line: %w", err)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan journal: %w", err)
	}
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].OccurredAt.Before(events[j].OccurredAt)
	})
	return events, nil
}

func (s *Store) eventPath(runwayID string) string {
	return filepath.Join(s.root, "events", runwayID+".ndjson")
}

func (s *Store) loadSequences() error {
	entries, err := os.ReadDir(filepath.Join(s.root, "events"))
	if err != nil {
		return fmt.Errorf("read journal directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".ndjson" {
			continue
		}
		runwayID := entry.Name()[:len(entry.Name())-len(".ndjson")]
		events, err := s.Events(runwayID)
		if err != nil {
			return err
		}
		for _, event := range events {
			key := model.EventKey(event)
			if event.Sequence > s.sequences[key] {
				s.sequences[key] = event.Sequence
			}
		}
	}
	return nil
}
