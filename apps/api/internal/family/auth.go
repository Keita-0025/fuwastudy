package family

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/scrypt"
)

const (
	SessionCookieName    = "fuwastudy_session"
	sessionLifetime      = 30 * 24 * time.Hour
	parentUnlockDuration = 30 * time.Minute
	maxPinFailures       = 5
	pinLockoutDuration   = 5 * time.Minute
	maxChildNameRunes    = 40
	maxChildrenPerFamily = 20
)

var (
	ErrChildNotFound      = errors.New("この子どもプロフィールには切り替えられません")
	ErrInvalidChildName   = errors.New("お子さまのお名前を1〜40文字で入力してください")
	ErrInvalidTheme       = errors.New("テーマの指定が正しくありません")
	ErrMaxChildrenReached = errors.New("登録できるお子さまの上限（20人）に達しています")
)

type Clock interface {
	Now() time.Time
}

type Randomizer interface {
	Bytes(n int) ([]byte, error)
}

type pinAttemptTracker struct {
	failures    int
	lockedUntil time.Time
}

type AuthService struct {
	store        Store
	clock        Clock
	rng          Randomizer
	devMode      bool
	defaultAccMu sync.RWMutex
	defaultAcc   *Account
	pinMu        sync.Mutex
	pinTrackers  map[string]*pinAttemptTracker
}

func NewAuthService(store Store, clock Clock, rng Randomizer, devMode bool) *AuthService {
	return &AuthService{
		store:       store,
		clock:       clock,
		rng:         rng,
		devMode:     devMode,
		pinTrackers: make(map[string]*pinAttemptTracker),
	}
}

func (a *AuthService) BootstrapAccount(ctx context.Context, email, password, parentPIN, childName string) (Account, error) {
	if email == "" || password == "" || parentPIN == "" {
		return Account{}, errors.New("bootstrap credentials must not be empty")
	}
	existing, ok, err := a.store.GetAccountByEmail(ctx, email)
	if err != nil {
		return Account{}, err
	}
	if ok {
		if _, err := a.EnsureDefaultChild(ctx, existing); err != nil {
			return Account{}, err
		}
		accCopy := existing
		a.defaultAccMu.Lock()
		a.defaultAcc = &accCopy
		a.defaultAccMu.Unlock()
		return existing, nil
	}
	pwHash, err := HashSecret(password, a.rng.Bytes)
	if err != nil {
		return Account{}, err
	}
	pinHash, err := HashSecret(parentPIN, a.rng.Bytes)
	if err != nil {
		return Account{}, err
	}
	acc := Account{
		ID:              "fam_primary",
		Email:           email,
		PasswordHash:    pwHash,
		ParentPINHash:   pinHash,
		ChildID:         "child_primary",
		ChildName:       childName,
		Timezone:        DefaultTimezone,
		DayRolloverHour: DefaultDayRolloverHour,
		StartedAt:       a.clock.Now(),
	}
	if err := a.store.UpsertAccount(ctx, acc); err != nil {
		return Account{}, err
	}
	if _, err := a.EnsureDefaultChild(ctx, acc); err != nil {
		return Account{}, err
	}
	accCopy := acc
	a.defaultAccMu.Lock()
	a.defaultAcc = &accCopy
	a.defaultAccMu.Unlock()
	return acc, nil
}

func (a *AuthService) DevMode() bool { return a.devMode }

func (a *AuthService) EnsureDefaultChild(ctx context.Context, acc Account) ([]ChildProfile, error) {
	children, err := a.store.ListChildren(ctx, acc.ID)
	if err != nil {
		return nil, err
	}
	if len(children) > 0 || acc.ChildID == "" {
		if children == nil {
			children = []ChildProfile{}
		}
		return children, nil
	}
	startedAt := acc.StartedAt
	if startedAt.IsZero() {
		startedAt = a.clock.Now()
	}
	name := strings.TrimSpace(acc.ChildName)
	if name == "" {
		name = "お子さま"
	}
	first := ChildProfile{
		ID:        acc.ChildID,
		FamilyID:  acc.ID,
		Name:      name,
		ThemeID:   "sky",
		StartedAt: startedAt,
		CreatedAt: startedAt,
	}
	if err := a.store.CreateChild(ctx, first); err != nil {
		return nil, err
	}
	children, err = a.store.ListChildren(ctx, acc.ID)
	if err != nil {
		return nil, err
	}
	if children == nil {
		children = []ChildProfile{}
	}
	return children, nil
}

func (a *AuthService) ListChildren(ctx context.Context, acc Account) ([]ChildProfile, error) {
	return a.EnsureDefaultChild(ctx, acc)
}

func (a *AuthService) CreateChild(ctx context.Context, acc Account, name, themeID string) (ChildProfile, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > maxChildNameRunes {
		return ChildProfile{}, ErrInvalidChildName
	}
	theme := strings.TrimSpace(themeID)
	if theme == "" {
		theme = "sky"
	}
	if !isValidChildTheme(theme) {
		return ChildProfile{}, ErrInvalidTheme
	}
	existing, err := a.EnsureDefaultChild(ctx, acc)
	if err != nil {
		return ChildProfile{}, err
	}
	if len(existing) >= maxChildrenPerFamily {
		return ChildProfile{}, ErrMaxChildrenReached
	}
	raw, err := a.rng.Bytes(8)
	if err != nil {
		return ChildProfile{}, err
	}
	now := a.clock.Now()
	child := ChildProfile{
		ID:        "child_" + hex.EncodeToString(raw),
		FamilyID:  acc.ID,
		Name:      trimmed,
		ThemeID:   theme,
		StartedAt: now,
		CreatedAt: now,
	}
	if err := a.store.CreateChild(ctx, child); err != nil {
		return ChildProfile{}, err
	}
	return child, nil
}

func (a *AuthService) UpdateChildName(ctx context.Context, acc Account, childID, name string) (ChildProfile, error) {
	targetID := strings.TrimSpace(childID)
	if targetID == "" {
		return ChildProfile{}, ErrChildNotFound
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > maxChildNameRunes {
		return ChildProfile{}, ErrInvalidChildName
	}
	if _, err := a.EnsureDefaultChild(ctx, acc); err != nil {
		return ChildProfile{}, err
	}
	updated, err := a.store.UpdateChildName(ctx, acc.ID, targetID, trimmed)
	if err != nil {
		return ChildProfile{}, err
	}
	a.defaultAccMu.Lock()
	if a.defaultAcc != nil && a.defaultAcc.ID == acc.ID && a.defaultAcc.ChildID == updated.ID {
		a.defaultAcc.ChildName = updated.Name
	}
	a.defaultAccMu.Unlock()
	return updated, nil
}

func (a *AuthService) UpdateChildTheme(ctx context.Context, familyID, childID, themeID string) error {
	if !isValidChildTheme(themeID) {
		return ErrInvalidTheme
	}
	return a.store.UpdateChildTheme(ctx, familyID, childID, themeID)
}

func (a *AuthService) SwitchActiveChild(ctx context.Context, rawToken string, acc Account, childID string) (ChildProfile, error) {
	targetID := strings.TrimSpace(childID)
	if targetID == "" {
		return ChildProfile{}, ErrChildNotFound
	}
	children, err := a.EnsureDefaultChild(ctx, acc)
	if err != nil {
		return ChildProfile{}, err
	}
	for _, c := range children {
		if c.ID == targetID {
			if err := a.store.UpdateSessionActiveChild(ctx, hashToken(rawToken), c.ID); err != nil {
				return ChildProfile{}, err
			}
			return c, nil
		}
	}
	return ChildProfile{}, ErrChildNotFound
}

func (a *AuthService) ResolveActiveChild(ctx context.Context, sess Session, acc Account) (ChildProfile, []ChildProfile, error) {
	children, err := a.EnsureDefaultChild(ctx, acc)
	if err != nil {
		return ChildProfile{}, nil, err
	}
	if sess.ActiveChildID != "" {
		for _, c := range children {
			if c.ID == sess.ActiveChildID {
				return c, children, nil
			}
		}
	}
	for _, c := range children {
		if c.ID == acc.ChildID {
			return c, children, nil
		}
	}
	if len(children) > 0 {
		return children[0], children, nil
	}
	return ChildProfile{
		ID:        acc.ChildID,
		FamilyID:  acc.ID,
		Name:      acc.ChildName,
		ThemeID:   "sky",
		StartedAt: acc.StartedAt,
		CreatedAt: acc.StartedAt,
	}, children, nil
}

func (a *AuthService) BuildSessionView(ctx context.Context, sess Session, acc Account) (AuthSessionView, error) {
	active, children, err := a.ResolveActiveChild(ctx, sess, acc)
	if err != nil {
		return AuthSessionView{}, err
	}
	if children == nil {
		children = []ChildProfile{}
	}
	return AuthSessionView{
		Authenticated:   true,
		ParentUnlocked:  a.IsParentUnlocked(sess),
		ChildID:         active.ID,
		ChildName:       active.Name,
		ActiveChildID:   active.ID,
		Timezone:        acc.EffectiveTimezone(),
		DayRolloverHour: acc.EffectiveDayRolloverHour(),
		Children:        children,
		FamilyEmail:     acc.Email,
		DevMode:         a.devMode,
	}, nil
}

func (a *AuthService) Login(ctx context.Context, email, password string) (string, Account, error) {
	acc, ok, err := a.store.GetAccountByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		return "", Account{}, err
	}
	if !ok || !VerifySecret(password, acc.PasswordHash) {
		return "", Account{}, errors.New("メールアドレスまたはパスワードが正しくありません")
	}
	token, err := a.issueSession(ctx, acc)
	return token, acc, err
}

func (a *AuthService) EnsureDevSession(ctx context.Context) (string, Account, error) {
	a.defaultAccMu.RLock()
	var acc Account
	hasDefault := a.defaultAcc != nil
	if hasDefault {
		acc = *a.defaultAcc
	}
	a.defaultAccMu.RUnlock()
	if !a.devMode || !hasDefault {
		return "", Account{}, errors.New("dev session unavailable")
	}
	if latest, ok, err := a.store.GetAccountByID(ctx, acc.ID); err == nil && ok {
		acc = latest
	}
	token, err := a.issueSession(ctx, acc)
	return token, acc, err
}

func (a *AuthService) ResolveSession(ctx context.Context, rawToken string) (Session, Account, bool, error) {
	if rawToken == "" {
		return Session{}, Account{}, false, nil
	}
	sess, ok, err := a.store.GetSession(ctx, hashToken(rawToken))
	if err != nil || !ok {
		return Session{}, Account{}, false, err
	}
	if a.clock.Now().After(sess.ExpiresAt) {
		_ = a.store.DeleteSession(ctx, sess.TokenHash)
		return Session{}, Account{}, false, nil
	}
	acc, ok, err := a.store.GetAccountByID(ctx, sess.FamilyID)
	if err != nil || !ok {
		return Session{}, Account{}, false, err
	}
	return sess, acc, true, nil
}

func (a *AuthService) VerifyParentPIN(ctx context.Context, rawToken, pin string) (AuthSessionView, error) {
	sess, acc, ok, err := a.ResolveSession(ctx, rawToken)
	if err != nil {
		return AuthSessionView{}, err
	}
	if !ok {
		return AuthSessionView{}, errors.New("ログインが必要です")
	}

	now := a.clock.Now()
	a.pinMu.Lock()
	tr := a.pinTrackers[acc.ID]
	if tr == nil {
		tr = &pinAttemptTracker{}
		a.pinTrackers[acc.ID] = tr
	}
	if now.Before(tr.lockedUntil) {
		a.pinMu.Unlock()
		return AuthSessionView{}, errors.New("親PINの入力回数が上限に達しました。5分後にやり直してください")
	}
	a.pinMu.Unlock()

	if !VerifySecret(strings.TrimSpace(pin), acc.ParentPINHash) {
		a.pinMu.Lock()
		tr.failures++
		if tr.failures >= maxPinFailures {
			tr.lockedUntil = now.Add(pinLockoutDuration)
			tr.failures = 0
		}
		a.pinMu.Unlock()
		return AuthSessionView{}, errors.New("親PINが正しくありません")
	}

	a.pinMu.Lock()
	tr.failures = 0
	tr.lockedUntil = time.Time{}
	a.pinMu.Unlock()

	until := now.Add(parentUnlockDuration)
	if err := a.store.UpdateSessionParentUnlock(ctx, sess.TokenHash, &until); err != nil {
		return AuthSessionView{}, err
	}
	sess.ParentUnlockedUntil = &until
	return a.BuildSessionView(ctx, sess, acc)
}

func (a *AuthService) LockParentSession(ctx context.Context, rawToken string) error {
	sess, _, ok, err := a.ResolveSession(ctx, rawToken)
	if err != nil || !ok {
		return err
	}
	return a.store.UpdateSessionParentUnlock(ctx, sess.TokenHash, nil)
}

func (a *AuthService) IsParentUnlocked(sess Session) bool {
	return sess.ParentUnlockedUntil != nil && a.clock.Now().Before(*sess.ParentUnlockedUntil)
}

func (a *AuthService) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return a.store.DeleteSession(ctx, hashToken(rawToken))
}

func (a *AuthService) issueSession(ctx context.Context, acc Account) (string, error) {
	children, err := a.EnsureDefaultChild(ctx, acc)
	if err != nil {
		return "", err
	}
	activeChildID := acc.ChildID
	if activeChildID == "" && len(children) > 0 {
		activeChildID = children[0].ID
	}
	raw, err := a.rng.Bytes(32)
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	sess := Session{
		TokenHash:     hashToken(token),
		FamilyID:      acc.ID,
		ActiveChildID: activeChildID,
		ExpiresAt:     a.clock.Now().Add(sessionLifetime),
	}
	if err := a.store.CreateSession(ctx, sess); err != nil {
		return "", err
	}
	return token, nil
}

func isValidChildTheme(themeID string) bool {
	switch themeID {
	case "sky", "pink", "lavender":
		return true
	default:
		return false
	}
}

func HashSecret(plain string, randBytes func(n int) ([]byte, error)) (string, error) {
	salt, err := randBytes(16)
	if err != nil {
		return "", err
	}
	dk, err := scrypt.Key([]byte(plain), salt, 16384, 8, 1, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("scrypt$%s$%s", hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

func VerifySecret(plain, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "scrypt" {
		return false
	}
	salt, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	dk, err := scrypt.Key([]byte(plain), salt, 16384, 8, 1, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(dk, expected) == 1
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
