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

	"golang.org/x/crypto/scrypt"
)

const (
	SessionCookieName    = "fuwastudy_session"
	sessionLifetime      = 30 * 24 * time.Hour
	parentUnlockDuration = 30 * time.Minute
	maxPinFailures       = 5
	pinLockoutDuration   = 5 * time.Minute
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
	store       Store
	clock       Clock
	rng         Randomizer
	devMode     bool
	defaultAcc  *Account
	pinMu       sync.Mutex
	pinTrackers map[string]*pinAttemptTracker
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
		a.defaultAcc = &existing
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
		ID:            "fam_primary",
		Email:         email,
		PasswordHash:  pwHash,
		ParentPINHash: pinHash,
		ChildID:       "child_primary",
		ChildName:     childName,
		StartedAt:     a.clock.Now(),
	}
	if err := a.store.UpsertAccount(ctx, acc); err != nil {
		return Account{}, err
	}
	a.defaultAcc = &acc
	return acc, nil
}

func (a *AuthService) DevMode() bool { return a.devMode }

func (a *AuthService) Login(ctx context.Context, email, password string) (string, Account, error) {
	acc, ok, err := a.store.GetAccountByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		return "", Account{}, err
	}
	if !ok || !VerifySecret(password, acc.PasswordHash) {
		return "", Account{}, errors.New("メールアドレスまたはパスワードが正しくありません")
	}
	token, err := a.issueSession(ctx, acc.ID)
	return token, acc, err
}

func (a *AuthService) EnsureDevSession(ctx context.Context) (string, Account, error) {
	if !a.devMode || a.defaultAcc == nil {
		return "", Account{}, errors.New("dev session unavailable")
	}
	token, err := a.issueSession(ctx, a.defaultAcc.ID)
	return token, *a.defaultAcc, err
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
	return AuthSessionView{
		Authenticated:  true,
		ParentUnlocked: true,
		ChildID:        acc.ChildID,
		ChildName:      acc.ChildName,
		FamilyEmail:    acc.Email,
		DevMode:        a.devMode,
	}, nil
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

func (a *AuthService) issueSession(ctx context.Context, familyID string) (string, error) {
	raw, err := a.rng.Bytes(32)
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	sess := Session{
		TokenHash: hashToken(token),
		FamilyID:  familyID,
		ExpiresAt: a.clock.Now().Add(sessionLifetime),
	}
	if err := a.store.CreateSession(ctx, sess); err != nil {
		return "", err
	}
	return token, nil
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
