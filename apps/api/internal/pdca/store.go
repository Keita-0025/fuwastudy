package pdca

import (
	"context"
	"sync"
)

type Store interface {
	ListProgress(ctx context.Context, childID string) ([]SkillProgress, error)
	GetProgress(ctx context.Context, childID, skillID string) (SkillProgress, bool, error)
	UpsertProgress(ctx context.Context, p SkillProgress) error

	HasAttemptByClientEventID(ctx context.Context, childID, clientEventID string) (bool, error)
	InsertAttempt(ctx context.Context, rec AttemptRecord) error
	ListAttempts(ctx context.Context, childID string) ([]AttemptRecord, error)

	UpsertCycle(ctx context.Context, cycle PDCACycle) error
	ListCycles(ctx context.Context, childID string) ([]PDCACycle, error)

	InsertHandwriting(ctx context.Context, rec HandwritingRecord) error
	ListHandwritings(ctx context.Context, childID string) ([]HandwritingRecord, error)
}

type MemoryStore struct {
	mu           sync.RWMutex
	progress     map[string]map[string]SkillProgress
	attempts     map[string][]AttemptRecord
	seenEventIDs map[string]bool
	cycles       map[string][]PDCACycle
	handwritings map[string][]HandwritingRecord
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		progress:     make(map[string]map[string]SkillProgress),
		attempts:     make(map[string][]AttemptRecord),
		seenEventIDs: make(map[string]bool),
		cycles:       make(map[string][]PDCACycle),
		handwritings: make(map[string][]HandwritingRecord),
	}
}

func (s *MemoryStore) ListProgress(_ context.Context, childID string) ([]SkillProgress, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.progress[childID]
	out := make([]SkillProgress, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	return out, nil
}

func (s *MemoryStore) GetProgress(_ context.Context, childID, skillID string) (SkillProgress, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.progress[childID][skillID]
	return p, ok, nil
}

func (s *MemoryStore) UpsertProgress(_ context.Context, p SkillProgress) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.progress[p.ChildID] == nil {
		s.progress[p.ChildID] = make(map[string]SkillProgress)
	}
	s.progress[p.ChildID][p.SkillID] = p
	return nil
}

func (s *MemoryStore) HasAttemptByClientEventID(_ context.Context, childID, clientEventID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.seenEventIDs[childID+"::"+clientEventID], nil
}

func (s *MemoryStore) InsertAttempt(_ context.Context, rec AttemptRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.ClientEventID != "" {
		s.seenEventIDs[rec.ChildID+"::"+rec.ClientEventID] = true
	}
	s.attempts[rec.ChildID] = append(s.attempts[rec.ChildID], rec)
	return nil
}

func (s *MemoryStore) ListAttempts(_ context.Context, childID string) ([]AttemptRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AttemptRecord, len(s.attempts[childID]))
	copy(out, s.attempts[childID])
	return out, nil
}

func (s *MemoryStore) UpsertCycle(_ context.Context, cycle PDCACycle) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.cycles[cycle.ChildID]
	for i := range list {
		if list[i].ID == cycle.ID {
			list[i] = cycle
			s.cycles[cycle.ChildID] = list
			return nil
		}
	}
	s.cycles[cycle.ChildID] = append([]PDCACycle{cycle}, list...)
	return nil
}

func (s *MemoryStore) ListCycles(_ context.Context, childID string) ([]PDCACycle, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PDCACycle, len(s.cycles[childID]))
	copy(out, s.cycles[childID])
	return out, nil
}

func (s *MemoryStore) InsertHandwriting(_ context.Context, rec HandwritingRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handwritings[rec.ChildID] = append([]HandwritingRecord{rec}, s.handwritings[rec.ChildID]...)
	return nil
}

func (s *MemoryStore) ListHandwritings(_ context.Context, childID string) ([]HandwritingRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HandwritingRecord, len(s.handwritings[childID]))
	copy(out, s.handwritings[childID])
	return out, nil
}
