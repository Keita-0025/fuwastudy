package pdca

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) ListProgress(ctx context.Context, childID string) ([]SkillProgress, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT child_id, skill_id, subject_id, mastery_state, practice_cleared, self_mastered,
		       consecutive_misses, next_review_at, last_practiced_at
		FROM skill_progress WHERE child_id = $1`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SkillProgress, 0)
	for rows.Next() {
		var p SkillProgress
		var st string
		if err := rows.Scan(&p.ChildID, &p.SkillID, &p.SubjectID, &st, &p.PracticeCleared, &p.SelfMastered, &p.ConsecutiveMisses, &p.NextReviewAt, &p.LastPracticedAt); err != nil {
			return nil, err
		}
		p.MasteryState = MasteryState(st)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetProgress(ctx context.Context, childID, skillID string) (SkillProgress, bool, error) {
	var p SkillProgress
	var st string
	err := s.pool.QueryRow(ctx, `
		SELECT child_id, skill_id, subject_id, mastery_state, practice_cleared, self_mastered,
		       consecutive_misses, next_review_at, last_practiced_at
		FROM skill_progress WHERE child_id = $1 AND skill_id = $2`, childID, skillID).
		Scan(&p.ChildID, &p.SkillID, &p.SubjectID, &st, &p.PracticeCleared, &p.SelfMastered, &p.ConsecutiveMisses, &p.NextReviewAt, &p.LastPracticedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SkillProgress{}, false, nil
		}
		return SkillProgress{}, false, err
	}
	p.MasteryState = MasteryState(st)
	return p, true, nil
}

func (s *PostgresStore) UpsertProgress(ctx context.Context, p SkillProgress) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO skill_progress (
			child_id, skill_id, subject_id, mastery_state, practice_cleared, self_mastered,
			consecutive_misses, next_review_at, last_practiced_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NOW())
		ON CONFLICT (child_id, skill_id) DO UPDATE SET
			mastery_state = EXCLUDED.mastery_state,
			practice_cleared = EXCLUDED.practice_cleared,
			self_mastered = EXCLUDED.self_mastered,
			consecutive_misses = EXCLUDED.consecutive_misses,
			next_review_at = EXCLUDED.next_review_at,
			last_practiced_at = EXCLUDED.last_practiced_at,
			updated_at = NOW()`,
		p.ChildID, p.SkillID, p.SubjectID, string(p.MasteryState), p.PracticeCleared, p.SelfMastered,
		p.ConsecutiveMisses, p.NextReviewAt, p.LastPracticedAt)
	return err
}

func (s *PostgresStore) HasAttemptByClientEventID(ctx context.Context, childID, clientEventID string) (bool, error) {
	if clientEventID == "" {
		return false, nil
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM attempt_logs WHERE child_id = $1 AND client_event_id = $2)`, childID, clientEventID).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) InsertAttempt(ctx context.Context, rec AttemptRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO attempt_logs (
			id, client_event_id, child_id, session_id, question_id, skill_id, subject_id,
			mode, selected_id, expected_id, is_correct, response_ms, used_hint,
			ignored_rapid_tap, discovery_completed, difficulty_tag, handwriting_id, answered_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		ON CONFLICT (child_id, client_event_id) DO NOTHING`,
		rec.ID, rec.ClientEventID, rec.ChildID, rec.SessionID, rec.QuestionID, rec.SkillID, rec.SubjectID,
		rec.Mode, rec.SelectedID, rec.ExpectedID, rec.IsCorrect, rec.ResponseMs, rec.UsedHint,
		rec.IgnoredRapidTap, rec.DiscoveryCompleted, rec.DifficultyTag, rec.HandwritingID, rec.AnsweredAt)
	return err
}

func (s *PostgresStore) ListAttempts(ctx context.Context, childID string) ([]AttemptRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, client_event_id, child_id, session_id, question_id, skill_id, subject_id,
		       mode, selected_id, expected_id, is_correct, response_ms, used_hint,
		       ignored_rapid_tap, discovery_completed, difficulty_tag, handwriting_id, answered_at
		FROM attempt_logs WHERE child_id = $1 ORDER BY answered_at ASC`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AttemptRecord, 0)
	for rows.Next() {
		var r AttemptRecord
		if err := rows.Scan(&r.ID, &r.ClientEventID, &r.ChildID, &r.SessionID, &r.QuestionID, &r.SkillID, &r.SubjectID,
			&r.Mode, &r.SelectedID, &r.ExpectedID, &r.IsCorrect, &r.ResponseMs, &r.UsedHint,
			&r.IgnoredRapidTap, &r.DiscoveryCompleted, &r.DifficultyTag, &r.HandwritingID, &r.AnsweredAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpsertCycle(ctx context.Context, c PDCACycle) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO pdca_cycles (
			id, child_id, skill_id, discovery_type, stumbled_at, discovery_completed_at,
			revenge_passed, revenge_passed_at, mastered_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			discovery_completed_at = EXCLUDED.discovery_completed_at,
			revenge_passed = EXCLUDED.revenge_passed,
			revenge_passed_at = EXCLUDED.revenge_passed_at,
			mastered_at = EXCLUDED.mastered_at`,
		c.ID, c.ChildID, c.SkillID, c.DiscoveryType, c.StumbledAt, c.DiscoveryCompletedAt,
		c.RevengePassed, c.RevengePassedAt, c.MasteredAt)
	return err
}

func (s *PostgresStore) ListCycles(ctx context.Context, childID string) ([]PDCACycle, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, child_id, skill_id, discovery_type, stumbled_at, discovery_completed_at,
		       revenge_passed, revenge_passed_at, mastered_at
		FROM pdca_cycles WHERE child_id = $1 ORDER BY stumbled_at DESC`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PDCACycle, 0)
	for rows.Next() {
		var c PDCACycle
		if err := rows.Scan(&c.ID, &c.ChildID, &c.SkillID, &c.DiscoveryType, &c.StumbledAt, &c.DiscoveryCompletedAt,
			&c.RevengePassed, &c.RevengePassedAt, &c.MasteredAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PostgresStore) InsertHandwriting(ctx context.Context, rec HandwritingRecord) error {
	strokesBytes, err := json.Marshal(rec.Strokes)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO handwriting_records (
			id, child_id, skill_id, target_char, guide_mode, score, passed, mirror_detected,
			strokes_json, storage_key, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		rec.ID, rec.ChildID, rec.SkillID, rec.TargetChar, rec.GuideMode, rec.Score, rec.Passed,
		rec.MirrorDetected, strokesBytes, rec.ImageURL, rec.CreatedAt)
	return err
}

func (s *PostgresStore) ListHandwritings(ctx context.Context, childID string) ([]HandwritingRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, child_id, skill_id, target_char, guide_mode, score, passed, mirror_detected,
		       strokes_json, storage_key, created_at
		FROM handwriting_records WHERE child_id = $1 ORDER BY created_at DESC LIMIT 50`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]HandwritingRecord, 0)
	for rows.Next() {
		var r HandwritingRecord
		var strokesRaw []byte
		if err := rows.Scan(&r.ID, &r.ChildID, &r.SkillID, &r.TargetChar, &r.GuideMode, &r.Score, &r.Passed,
			&r.MirrorDetected, &strokesRaw, &r.ImageURL, &r.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(strokesRaw, &r.Strokes)
		out = append(out, r)
	}
	return out, rows.Err()
}
