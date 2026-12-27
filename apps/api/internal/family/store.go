package family

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"
)

type Store interface {
	UpsertAccount(ctx context.Context, acc Account) error
	GetAccountByEmail(ctx context.Context, email string) (Account, bool, error)
	GetAccountByID(ctx context.Context, id string) (Account, bool, error)
	ListAccounts(ctx context.Context) ([]Account, error)

	ListChildren(ctx context.Context, familyID string) ([]ChildProfile, error)
	CreateChild(ctx context.Context, child ChildProfile) error
	UpdateChildTheme(ctx context.Context, familyID, childID, themeID string) error

	CreateSession(ctx context.Context, sess Session) error
	GetSession(ctx context.Context, tokenHash string) (Session, bool, error)
	UpdateSessionParentUnlock(ctx context.Context, tokenHash string, until *time.Time) error
	UpdateSessionActiveChild(ctx context.Context, tokenHash string, childID string) error
	DeleteSession(ctx context.Context, tokenHash string) error

	SaveLineReport(ctx context.Context, rec LineReportRecord) error
	ListLineReports(ctx context.Context, familyID string) ([]LineReportRecord, error)
}

type MemoryStore struct {
	mu       sync.RWMutex
	accounts map[string]Account
	children map[string]ChildProfile
	sessions map[string]Session
	reports  map[string][]LineReportRecord
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		accounts: make(map[string]Account),
		children: make(map[string]ChildProfile),
		sessions: make(map[string]Session),
		reports:  make(map[string][]LineReportRecord),
	}
}

func (s *MemoryStore) UpsertAccount(_ context.Context, acc Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc.Timezone = acc.EffectiveTimezone()
	acc.DayRolloverHour = acc.EffectiveDayRolloverHour()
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

func (s *MemoryStore) ListChildren(_ context.Context, familyID string) ([]ChildProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ChildProfile, 0)
	for _, c := range s.children {
		if c.FamilyID == familyID {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b ChildProfile) int {
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.Before(b.CreatedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

func (s *MemoryStore) CreateChild(_ context.Context, child ChildProfile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.children[child.ID]; exists {
		return nil
	}
	s.children[child.ID] = child
	return nil
}

func (s *MemoryStore) UpdateChildTheme(_ context.Context, familyID, childID, themeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.children[childID]; ok && c.FamilyID == familyID {
		c.ThemeID = themeID
		s.children[childID] = c
	}
	return nil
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

func (s *MemoryStore) UpdateSessionActiveChild(_ context.Context, tokenHash string, childID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[tokenHash]; ok {
		sess.ActiveChildID = childID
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
