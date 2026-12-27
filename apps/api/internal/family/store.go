package family

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	UpsertAccount(ctx context.Context, acc Account) error
	GetAccountByEmail(ctx context.Context, email string) (Account, bool, error)
	GetAccountByID(ctx context.Context, id string) (Account, bool, error)
	ListAccounts(ctx context.Context) ([]Account, error)

	CreateSession(ctx context.Context, sess Session) error
	GetSession(ctx context.Context, tokenHash string) (Session, bool, error)
	UpdateSessionParentUnlock(ctx context.Context, tokenHash string, until *time.Time) error
	DeleteSession(ctx context.Context, tokenHash string) error

	SaveLineReport(ctx context.Context, rec LineReportRecord) error
	ListLineReports(ctx context.Context, familyID string) ([]LineReportRecord, error)
}

type MemoryStore struct {
	mu       sync.RWMutex
	accounts map[string]Account
	sessions map[string]Session
	reports  map[string][]LineReportRecord
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		accounts: make(map[string]Account),
		sessions: make(map[string]Session),
		reports:  make(map[string][]LineReportRecord),
	}
}

func (s *MemoryStore) UpsertAccount(_ context.Context, acc Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[acc.ID] = acc
	return nil
}

func (s *MemoryStore) GetAccountByEmail(_ context.Context, email string) (Account, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.accounts {
		if a.Email == email {
			return a, true, nil
		}
	}
	return Account{}, false, nil
}

func (s *MemoryStore) GetAccountByID(_ context.Context, id string) (Account, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.accounts[id]
	return a, ok, nil
}

func (s *MemoryStore) ListAccounts(_ context.Context) ([]Account, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Account, 0, len(s.accounts))
	for _, a := range s.accounts {
		out = append(out, a)
	}
	return out, nil
}

func (s *MemoryStore) CreateSession(_ context.Context, sess Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.TokenHash] = sess
	return nil
}

func (s *MemoryStore) GetSession(_ context.Context, tokenHash string) (Session, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[tokenHash]
	return sess, ok, nil
}

func (s *MemoryStore) UpdateSessionParentUnlock(_ context.Context, tokenHash string, until *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[tokenHash]; ok {
		sess.ParentUnlockedUntil = until
		s.sessions[tokenHash] = sess
	}
	return nil
}

func (s *MemoryStore) DeleteSession(_ context.Context, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, tokenHash)
	return nil
}

func (s *MemoryStore) SaveLineReport(_ context.Context, rec LineReportRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports[rec.FamilyID] = append([]LineReportRecord{rec}, s.reports[rec.FamilyID]...)
	return nil
}

func (s *MemoryStore) ListLineReports(_ context.Context, familyID string) ([]LineReportRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]LineReportRecord, len(s.reports[familyID]))
	copy(out, s.reports[familyID])
	return out, nil
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) UpsertAccount(ctx context.Context, acc Account) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO families (id, email, password_hash, parent_pin_hash, child_id, child_name, started_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			email = EXCLUDED.email,
			password_hash = EXCLUDED.password_hash,
			parent_pin_hash = EXCLUDED.parent_pin_hash,
			child_name = EXCLUDED.child_name`,
		acc.ID, acc.Email, acc.PasswordHash, acc.ParentPINHash, acc.ChildID, acc.ChildName, acc.StartedAt)
	return err
}

func (s *PostgresStore) GetAccountByEmail(ctx context.Context, email string) (Account, bool, error) {
	var a Account
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, parent_pin_hash, child_id, child_name, started_at
		FROM families WHERE email = $1`, email).
		Scan(&a.ID, &a.Email, &a.PasswordHash, &a.ParentPINHash, &a.ChildID, &a.ChildName, &a.StartedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Account{}, false, nil
		}
		return Account{}, false, err
	}
	return a, true, nil
}

func (s *PostgresStore) GetAccountByID(ctx context.Context, id string) (Account, bool, error) {
	var a Account
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, parent_pin_hash, child_id, child_name, started_at
		FROM families WHERE id = $1`, id).
		Scan(&a.ID, &a.Email, &a.PasswordHash, &a.ParentPINHash, &a.ChildID, &a.ChildName, &a.StartedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Account{}, false, nil
		}
		return Account{}, false, err
	}
	return a, true, nil
}

func (s *PostgresStore) ListAccounts(ctx context.Context) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, email, password_hash, parent_pin_hash, child_id, child_name, started_at
		FROM families ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Account, 0)
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Email, &a.PasswordHash, &a.ParentPINHash, &a.ChildID, &a.ChildName, &a.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *PostgresStore) CreateSession(ctx context.Context, sess Session) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO family_sessions (token_hash, family_id, parent_unlocked_until, expires_at)
		VALUES ($1,$2,$3,$4)`,
		sess.TokenHash, sess.FamilyID, sess.ParentUnlockedUntil, sess.ExpiresAt)
	return err
}

func (s *PostgresStore) GetSession(ctx context.Context, tokenHash string) (Session, bool, error) {
	var sess Session
	err := s.pool.QueryRow(ctx, `
		SELECT token_hash, family_id, parent_unlocked_until, expires_at
		FROM family_sessions WHERE token_hash = $1`, tokenHash).
		Scan(&sess.TokenHash, &sess.FamilyID, &sess.ParentUnlockedUntil, &sess.ExpiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, false, nil
		}
		return Session{}, false, err
	}
	return sess, true, nil
}

func (s *PostgresStore) UpdateSessionParentUnlock(ctx context.Context, tokenHash string, until *time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE family_sessions SET parent_unlocked_until = $1 WHERE token_hash = $2`, until, tokenHash)
	return err
}

func (s *PostgresStore) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM family_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *PostgresStore) SaveLineReport(ctx context.Context, rec LineReportRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO line_reports (
			id, family_id, report_date, delivery_mode, status, highlights,
			best_handwriting_url, best_handwriting_char, trying_now, parent_url, message_text
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		rec.ID, rec.FamilyID, rec.Date, rec.DeliveryMode, rec.Status, rec.Highlights,
		rec.BestHandwritingURL, rec.BestHandwritingChar, rec.TryingNow, rec.ParentURL, rec.MessageText)
	return err
}

func (s *PostgresStore) ListLineReports(ctx context.Context, familyID string) ([]LineReportRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, family_id, TO_CHAR(report_date, 'YYYY-MM-DD'), delivery_mode, status,
		       highlights, best_handwriting_url, best_handwriting_char, trying_now,
		       parent_url, message_text, created_at
		FROM line_reports WHERE family_id = $1 ORDER BY created_at DESC LIMIT 20`, familyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LineReportRecord, 0)
	for rows.Next() {
		var r LineReportRecord
		var createdAt time.Time
		if err := rows.Scan(&r.ID, &r.FamilyID, &r.Date, &r.DeliveryMode, &r.Status,
			&r.Highlights, &r.BestHandwritingURL, &r.BestHandwritingChar, &r.TryingNow,
			&r.ParentURL, &r.MessageText, &createdAt); err != nil {
			return nil, err
		}
		r.CreatedAt = createdAt.Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}
