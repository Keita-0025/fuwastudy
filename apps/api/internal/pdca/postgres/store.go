package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ pdca.Store = (*Store)(nil)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) ListProgress(ctx context.Context, childID string) ([]pdca.SkillProgress, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT child_id, skill_id, subject_id, mastery_state, practice_cleared, self_mastered,
		       consecutive_misses, next_review_at, last_practiced_at
		FROM skill_progress WHERE child_id = $1`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]pdca.SkillProgress, 0)
	for rows.Next() {
		var p pdca.SkillProgress
		var st string
		if err := rows.Scan(&p.ChildID, &p.SkillID, &p.SubjectID, &st, &p.PracticeCleared, &p.SelfMastered, &p.ConsecutiveMisses, &p.NextReviewAt, &p.LastPracticedAt); err != nil {
			return nil, err
		}
		p.MasteryState = pdca.MasteryState(st)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetProgress(ctx context.Context, childID, skillID string) (pdca.SkillProgress, bool, error) {
	var p pdca.SkillProgress
	var st string
	err := s.pool.QueryRow(ctx, `
		SELECT child_id, skill_id, subject_id, mastery_state, practice_cleared, self_mastered,
		       consecutive_misses, next_review_at, last_practiced_at
		FROM skill_progress WHERE child_id = $1 AND skill_id = $2`, childID, skillID).
		Scan(&p.ChildID, &p.SkillID, &p.SubjectID, &st, &p.PracticeCleared, &p.SelfMastered, &p.ConsecutiveMisses, &p.NextReviewAt, &p.LastPracticedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return pdca.SkillProgress{}, false, nil
		}
		return pdca.SkillProgress{}, false, err
	}
	p.MasteryState = pdca.MasteryState(st)
	return p, true, nil
}

func (s *Store) UpsertProgress(ctx context.Context, p pdca.SkillProgress) error {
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

func (s *Store) HasAttemptByClientEventID(ctx context.Context, childID, clientEventID string) (bool, error) {
	if clientEventID == "" {
		return false, nil
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM attempt_logs WHERE child_id = $1 AND client_event_id = $2)`, childID, clientEventID).Scan(&exists)
	return exists, err
}

func (s *Store) InsertAttempt(ctx context.Context, rec pdca.AttemptRecord) error {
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

func (s *Store) ListAttempts(ctx context.Context, childID string) ([]pdca.AttemptRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, client_event_id, child_id, session_id, question_id, skill_id, subject_id,
		       mode, selected_id, expected_id, is_correct, response_ms, used_hint,
		       ignored_rapid_tap, discovery_completed, difficulty_tag, handwriting_id, answered_at
		FROM attempt_logs WHERE child_id = $1 ORDER BY answered_at ASC`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]pdca.AttemptRecord, 0)
	for rows.Next() {
		var r pdca.AttemptRecord
		if err := rows.Scan(&r.ID, &r.ClientEventID, &r.ChildID, &r.SessionID, &r.QuestionID, &r.SkillID, &r.SubjectID,
			&r.Mode, &r.SelectedID, &r.ExpectedID, &r.IsCorrect, &r.ResponseMs, &r.UsedHint,
			&r.IgnoredRapidTap, &r.DiscoveryCompleted, &r.DifficultyTag, &r.HandwritingID, &r.AnsweredAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpsertCycle(ctx context.Context, c pdca.PDCACycle) error {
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

func (s *Store) ListCycles(ctx context.Context, childID string) ([]pdca.PDCACycle, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, child_id, skill_id, discovery_type, stumbled_at, discovery_completed_at,
		       revenge_passed, revenge_passed_at, mastered_at
		FROM pdca_cycles WHERE child_id = $1 ORDER BY stumbled_at DESC`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]pdca.PDCACycle, 0)
	for rows.Next() {
		var c pdca.PDCACycle
		if err := rows.Scan(&c.ID, &c.ChildID, &c.SkillID, &c.DiscoveryType, &c.StumbledAt, &c.DiscoveryCompletedAt,
			&c.RevengePassed, &c.RevengePassedAt, &c.MasteredAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) InsertHandwriting(ctx context.Context, rec pdca.HandwritingRecord) error {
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

func (s *Store) ListHandwritings(ctx context.Context, childID string) ([]pdca.HandwritingRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, child_id, skill_id, target_char, guide_mode, score, passed, mirror_detected,
		       strokes_json, storage_key, created_at
		FROM handwriting_records WHERE child_id = $1 ORDER BY created_at DESC LIMIT 50`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]pdca.HandwritingRecord, 0)
	for rows.Next() {
		var r pdca.HandwritingRecord
		var strokesRaw []byte
		if err := rows.Scan(&r.ID, &r.ChildID, &r.SkillID, &r.TargetChar, &r.GuideMode, &r.Score, &r.Passed,
			&r.MirrorDetected, &strokesRaw, &r.ImageURL, &r.CreatedAt); err != nil {
			return nil, err
		}
		if len(strokesRaw) > 0 {
			if err := json.Unmarshal(strokesRaw, &r.Strokes); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
