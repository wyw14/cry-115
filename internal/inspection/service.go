package inspection

import (
	"fmt"
	"time"
)

type Service struct {
	sessions  *Sessions
	snapshots *Snapshotter
}

func NewService(sessions *Sessions, snapshots *Snapshotter) *Service {
	return &Service{sessions: sessions, snapshots: snapshots}
}

func (s *Service) Start(runwayID, cycleID string, zones []string) (Session, error) {
	if s.sessions == nil {
		return Session{}, fmt.Errorf("inspection sessions are not configured")
	}
	return s.sessions.Start(runwayID, cycleID, zones)
}

func (s *Service) Record(sessionID, zone, result, inspector string) (Session, error) {
	if s.sessions == nil {
		return Session{}, fmt.Errorf("inspection sessions are not configured")
	}
	session, err := s.sessions.Record(sessionID, zone, result, inspector, time.Now().UTC())
	if err != nil {
		return Session{}, err
	}
	if session.CompletedAt.IsZero() {
		return session, nil
	}
	if _, err := s.snapshots.Seal(session); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) Durable(runwayID, cycleID string) bool {
	return s.snapshots != nil && s.snapshots.Durable(runwayID, cycleID)
}

func (s *Service) List() []Session {
	if s.sessions == nil {
		return nil
	}
	return s.sessions.List()
}

func (s *Service) Restore() error {
	if s.snapshots == nil {
		return fmt.Errorf("inspection snapshots are not configured")
	}
	return s.snapshots.Restore()
}
