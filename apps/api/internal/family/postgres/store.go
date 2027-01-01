package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ family.Store = (*Store)(nil)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) UpsertAccount(ctx context.Context, acc family.Account) error {
	tz := acc.EffectiveTimezone()
	rollover := acc.EffectiveDayRolloverHour()
	freq := acc.EffectiveLineReportFrequency()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO families (id, email, password_hash, parent_pin_hash, child_id, child_name, timezone, day_rollover_hour, line_report_frequency, started_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			email = EXCLUDED.email,
			password_hash = EXCLUDED.password_hash,
			parent_pin_hash = EXCLUDED.parent_pin_hash,
			child_name = EXCLUDED.child_name,
			timezone = EXCLUDED.timezone,
			day_rollover_hour = EXCLUDED.day_rollover_hour,
			line_report_frequency = EXCLUDED.line_report_frequency`,
		acc.ID, acc.Email, acc.PasswordHash, acc.ParentPINHash, acc.ChildID, acc.ChildName, tz, rollover, freq, acc.StartedAt)
	return err
}

func (s *Store) GetAccountByEmail(ctx context.Context, email string) (family.Account, bool, error) {
	var a family.Account
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, parent_pin_hash, child_id, child_name, timezone, day_rollover_hour, line_report_frequency, started_at
		FROM families WHERE email = $1`, email).
		Scan(&a.ID, &a.Email, &a.PasswordHash, &a.ParentPINHash, &a.ChildID, &a.ChildName, &a.Timezone, &a.DayRolloverHour, &a.LineReportFrequency, &a.StartedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return family.Account{}, false, nil
		}
		return family.Account{}, false, err
	}
	return a, true, nil
}

func (s *Store) GetAccountByID(ctx context.Context, id string) (family.Account, bool, error) {
	var a family.Account
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, parent_pin_hash, child_id, child_name, timezone, day_rollover_hour, line_report_frequency, started_at
		FROM families WHERE id = $1`, id).
		Scan(&a.ID, &a.Email, &a.PasswordHash, &a.ParentPINHash, &a.ChildID, &a.ChildName, &a.Timezone, &a.DayRolloverHour, &a.LineReportFrequency, &a.StartedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return family.Account{}, false, nil
		}
		return family.Account{}, false, err
	}
	return a, true, nil
}

func (s *Store) ListAccounts(ctx context.Context) ([]family.Account, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, email, password_hash, parent_pin_hash, child_id, child_name, timezone, day_rollover_hour, line_report_frequency, started_at
		FROM families ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]family.Account, 0)
	for rows.Next() {
		var a family.Account
		if err := rows.Scan(&a.ID, &a.Email, &a.PasswordHash, &a.ParentPINHash, &a.ChildID, &a.ChildName, &a.Timezone, &a.DayRolloverHour, &a.LineReportFrequency, &a.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateLineReportFrequency(ctx context.Context, familyID, frequency string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE families SET line_report_frequency = $1 WHERE id = $2`,
		frequency, familyID)
	return err
}

func (s *Store) ListChildren(ctx context.Context, familyID string) ([]family.ChildProfile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, family_id, name, theme_id, started_at, created_at
		FROM children WHERE family_id = $1 ORDER BY created_at ASC, id ASC`, familyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]family.ChildProfile, 0)
	for rows.Next() {
		var c family.ChildProfile
		if err := rows.Scan(&c.ID, &c.FamilyID, &c.Name, &c.ThemeID, &c.StartedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CreateChild(ctx context.Context, child family.ChildProfile) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO children (id, family_id, name, theme_id, started_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO NOTHING`,
		child.ID, child.FamilyID, child.Name, child.ThemeID, child.StartedAt, child.CreatedAt)
	return err
}

func (s *Store) UpdateChildName(ctx context.Context, familyID, childID, name string) (family.ChildProfile, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return family.ChildProfile{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var updated family.ChildProfile
	err = tx.QueryRow(ctx, `
		UPDATE children
		SET name = $1
		WHERE family_id = $2 AND id = $3
		RETURNING id, family_id, name, theme_id, started_at, created_at`,
		name, familyID, childID,
	).Scan(&updated.ID, &updated.FamilyID, &updated.Name, &updated.ThemeID, &updated.StartedAt, &updated.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return family.ChildProfile{}, family.ErrChildNotFound
		}
		return family.ChildProfile{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE families
		SET child_name = $1
		WHERE id = $2 AND child_id = $3`,
		name, familyID, childID,
	); err != nil {
		return family.ChildProfile{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return family.ChildProfile{}, err
	}
	return updated, nil
}

func (s *Store) UpdateChildTheme(ctx context.Context, familyID, childID, themeID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE children SET theme_id = $1 WHERE family_id = $2 AND id = $3`,
		themeID, familyID, childID)
	return err
}

func (s *Store) CreateSession(ctx context.Context, sess family.Session) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO family_sessions (token_hash, family_id, active_child_id, parent_unlocked_until, expires_at)
		VALUES ($1,$2,$3,$4,$5)`,
		sess.TokenHash, sess.FamilyID, sess.ActiveChildID, sess.ParentUnlockedUntil, sess.ExpiresAt)
	return err
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (family.Session, bool, error) {
	var sess family.Session
	err := s.pool.QueryRow(ctx, `
		SELECT token_hash, family_id, active_child_id, parent_unlocked_until, expires_at
		FROM family_sessions WHERE token_hash = $1`, tokenHash).
		Scan(&sess.TokenHash, &sess.FamilyID, &sess.ActiveChildID, &sess.ParentUnlockedUntil, &sess.ExpiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return family.Session{}, false, nil
		}
		return family.Session{}, false, err
	}
	return sess, true, nil
}

func (s *Store) UpdateSessionParentUnlock(ctx context.Context, tokenHash string, until *time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE family_sessions SET parent_unlocked_until = $1 WHERE token_hash = $2`, until, tokenHash)
	return err
}

func (s *Store) UpdateSessionActiveChild(ctx context.Context, tokenHash string, childID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE family_sessions SET active_child_id = $1 WHERE token_hash = $2`, childID, tokenHash)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM family_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *Store) SaveLineReport(ctx context.Context, rec family.LineReportRecord) error {
	triggerSource := rec.TriggerSource
	if triggerSource == "" {
		triggerSource = family.LineTriggerManual
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO line_reports (
			id, family_id, child_id, report_date, trigger_source, retry_key, delivery_mode, status,
			highlights, best_handwriting_url, best_handwriting_char, trying_now, parent_url, message_text
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (id) DO UPDATE SET
			delivery_mode = EXCLUDED.delivery_mode,
			status = EXCLUDED.status`,
		rec.ID, rec.FamilyID, rec.ChildID, rec.Date, triggerSource, rec.RetryKey, rec.DeliveryMode, rec.Status,
		rec.Highlights, rec.BestHandwritingURL, rec.BestHandwritingChar, rec.TryingNow, rec.ParentURL, rec.MessageText)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_line_reports_scheduled_unique" {
			return family.ErrDuplicateScheduledReport
		}
		return err
	}
	return nil
}

func (s *Store) HasScheduledLineReport(ctx context.Context, familyID, childID, reportDate string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM line_reports
			WHERE family_id = $1
			  AND child_id = $2
			  AND report_date = $3
			  AND trigger_source = 'scheduled'
			  AND status IN ('sent', 'preview_saved')
		)`, familyID, childID, reportDate).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

func (s *Store) FindLatestScheduledLineReport(ctx context.Context, familyID, childID, reportDate, retryKey string) (family.LineReportRecord, bool, error) {
	var r family.LineReportRecord
	var createdAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, family_id, child_id, TO_CHAR(report_date, 'YYYY-MM-DD'), trigger_source, retry_key,
		       delivery_mode, status, highlights, best_handwriting_url, best_handwriting_char,
		       trying_now, parent_url, message_text, created_at
		FROM line_reports
		WHERE family_id = $1
		  AND child_id = $2
		  AND report_date = $3
		  AND trigger_source = 'scheduled'
		  AND retry_key = $4
		ORDER BY created_at DESC, id DESC
		LIMIT 1`, familyID, childID, reportDate, retryKey).Scan(
		&r.ID, &r.FamilyID, &r.ChildID, &r.Date, &r.TriggerSource, &r.RetryKey,
		&r.DeliveryMode, &r.Status, &r.Highlights, &r.BestHandwritingURL, &r.BestHandwritingChar,
		&r.TryingNow, &r.ParentURL, &r.MessageText, &createdAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return family.LineReportRecord{}, false, nil
		}
		return family.LineReportRecord{}, false, err
	}
	r.CreatedAt = createdAt.Format(time.RFC3339)
	return r, true, nil
}

func (s *Store) ListLineReports(ctx context.Context, familyID string) ([]family.LineReportRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, family_id, child_id, TO_CHAR(report_date, 'YYYY-MM-DD'), trigger_source, retry_key,
		       delivery_mode, status, highlights, best_handwriting_url, best_handwriting_char,
		       trying_now, parent_url, message_text, created_at
		FROM line_reports WHERE family_id = $1 ORDER BY created_at DESC LIMIT 20`, familyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]family.LineReportRecord, 0)
	for rows.Next() {
		var r family.LineReportRecord
		var createdAt time.Time
		if err := rows.Scan(&r.ID, &r.FamilyID, &r.ChildID, &r.Date, &r.TriggerSource, &r.RetryKey,
			&r.DeliveryMode, &r.Status, &r.Highlights, &r.BestHandwritingURL, &r.BestHandwritingChar,
			&r.TryingNow, &r.ParentURL, &r.MessageText, &createdAt); err != nil {
			return nil, err
		}
		r.CreatedAt = createdAt.Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}
