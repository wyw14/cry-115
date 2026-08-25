package lighting

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"runwayguard/internal/journal"
	"runwayguard/internal/model"
)

type Scenes struct {
	mu       sync.RWMutex
	current  map[string]model.LightingScene
	revision map[string]uint64
	budget   *Budget
	journal  *journal.Store
	watchers []func(model.LightingScene)
}

func NewScenes(budget *Budget, store *journal.Store) *Scenes {
	return &Scenes{
		current:  make(map[string]model.LightingScene),
		revision: make(map[string]uint64),
		budget:   budget,
		journal:  store,
	}
}

func sceneKey(runwayID, end string) string {
	return model.NormalizeRunwayID(runwayID) + ":" + model.NormalizeEnd(end)
}

func (s *Scenes) Request(runwayID, end, name string, brightness, amps int) (model.LightingScene, error) {
	if err := model.ValidatePercent(brightness); err != nil {
		return model.LightingScene{}, err
	}
	if amps <= 0 {
		return model.LightingScene{}, fmt.Errorf("scene current must be positive")
	}
	runwayID = model.NormalizeRunwayID(runwayID)
	end = model.NormalizeEnd(end)
	key := sceneKey(runwayID, end)
	commandID := uuid.NewString()
	if err := s.budget.Reserve(runwayID, end, commandID, amps); err != nil {
		return model.LightingScene{}, err
	}
	s.mu.Lock()
	previous, hadPrevious := s.current[key]
	s.revision[key]++
	scene := model.LightingScene{
		CommandID:  commandID,
		RunwayID:   runwayID,
		End:        end,
		Name:       name,
		Revision:   s.revision[key],
		Epoch:      previous.Epoch + 1,
		Amps:       amps,
		Brightness: brightness,
		IssuedAt:   time.Now().UTC(),
	}
	s.current[key] = scene
	watchers := append([]func(model.LightingScene){}, s.watchers...)
	s.mu.Unlock()
	if hadPrevious {
		s.budget.Release(runwayID, end, previous.CommandID)
	}
	if err := s.record(scene, "lighting.scene.requested"); err != nil {
		s.budget.Release(runwayID, end, commandID)
		return model.LightingScene{}, err
	}
	for _, watcher := range watchers {
		watcher(scene)
	}
	return scene, nil
}

func (s *Scenes) Acknowledge(runwayID, end, commandID string, revision, epoch uint64) (model.LightingScene, error) {
	key := sceneKey(runwayID, end)
	s.mu.Lock()
	scene, ok := s.current[key]
	if !ok {
		s.mu.Unlock()
		return model.LightingScene{}, fmt.Errorf("lighting scene not found")
	}
	if scene.CommandID != commandID || scene.Revision != revision || scene.Epoch != epoch {
		s.mu.Unlock()
		return model.LightingScene{}, fmt.Errorf("lighting acknowledgement does not match active command")
	}
	scene.Ready = true
	scene.AckedAt = time.Now().UTC()
	s.current[key] = scene
	watchers := append([]func(model.LightingScene){}, s.watchers...)
	s.mu.Unlock()
	if err := s.record(scene, "lighting.scene.acknowledged"); err != nil {
		return model.LightingScene{}, err
	}
	for _, watcher := range watchers {
		watcher(scene)
	}
	return scene, nil
}

func (s *Scenes) Ready(runwayID string) bool {
	runwayID = model.NormalizeRunwayID(runwayID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	found := false
	for _, scene := range s.current {
		if scene.RunwayID == runwayID {
			found = true
			if !scene.Ready {
				return false
			}
		}
	}
	return found
}

func (s *Scenes) Get(runwayID, end string) (model.LightingScene, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	scene, ok := s.current[sceneKey(runwayID, end)]
	return scene, ok
}

func (s *Scenes) List() []model.LightingScene {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.LightingScene, 0, len(s.current))
	for _, scene := range s.current {
		items = append(items, scene)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].RunwayID == items[j].RunwayID {
			return items[i].End < items[j].End
		}
		return items[i].RunwayID < items[j].RunwayID
	})
	return items
}

func (s *Scenes) Subscribe(watcher func(model.LightingScene)) {
	if watcher == nil {
		return
	}
	s.mu.Lock()
	s.watchers = append(s.watchers, watcher)
	s.mu.Unlock()
}

func (s *Scenes) Restore(scene model.LightingScene) error {
	if scene.RunwayID == "" || scene.End == "" || scene.CommandID == "" {
		return fmt.Errorf("invalid lighting scene snapshot")
	}
	key := sceneKey(scene.RunwayID, scene.End)
	s.mu.Lock()
	s.current[key] = scene
	if scene.Revision > s.revision[key] {
		s.revision[key] = scene.Revision
	}
	s.mu.Unlock()
	return nil
}

func (s *Scenes) record(scene model.LightingScene, kind string) error {
	if s.journal == nil {
		return nil
	}
	event, err := model.NewEvent(scene.RunwayID, "lighting", scene.CommandID, kind, scene.CommandID, scene)
	if err != nil {
		return err
	}
	_, err = s.journal.Append(event)
	return err
}
