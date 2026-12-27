package platform_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
)

func makeJWK(kid string, pub *rsa.PublicKey) map[string]string {
	eBytes := big.NewInt(int64(pub.E)).Bytes()
	return map[string]string{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": kid,
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(eBytes),
	}
}

func signTestJWT(t *testing.T, priv *rsa.PrivateKey, header map[string]any, claims map[string]any) string {
	t.Helper()
	hRaw, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	cRaw, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	hEnc := base64.RawURLEncoding.EncodeToString(hRaw)
	cEnc := base64.RawURLEncoding.EncodeToString(cRaw)
	signingInput := hEnc + "." + cEnc
	if priv == nil {
		return signingInput + ".unsigned"
	}
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestGoogleOIDCVerifierValidationAndRotation(t *testing.T) {
	key1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key1: %v", err)
	}
	key2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key2: %v", err)
	}
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate otherKey: %v", err)
	}

	var rotated atomic.Bool
	var jwksHits atomic.Int32
	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		jwksHits.Add(1)
		keys := []map[string]string{makeJWK("kid-1", &key1.PublicKey)}
		if rotated.Load() {
			keys = append(keys, makeJWK("kid-2", &key2.PublicKey))
		}
		w.Header().Set("Cache-Control", "public, max-age=600")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	defer jwksSrv.Close()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	clk := &platform.FixedClock{Current: now}
	verifier := platform.NewGoogleOIDCVerifierWithOptions(
		"https://fuwastudy.example.com/internal/jobs/daily-line-report",
		"scheduler-sa@project.iam.gserviceaccount.com",
		jwksSrv.URL,
		jwksSrv.Client(),
		clk,
	)

	validClaims := func() map[string]any {
		return map[string]any{
			"iss":            "https://accounts.google.com",
			"aud":            "https://fuwastudy.example.com/internal/jobs/daily-line-report",
			"email":          "scheduler-sa@project.iam.gserviceaccount.com",
			"email_verified": true,
			"iat":            now.Add(-1 * time.Minute).Unix(),
			"exp":            now.Add(10 * time.Minute).Unix(),
		}
	}

	tok := signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1", "typ": "JWT"}, validClaims())
	if err := verifier.Verify(context.Background(), tok); err != nil {
		t.Fatalf("expected valid OIDC token to succeed: %v", err)
	}
	if err := verifier.Verify(context.Background(), tok); err != nil {
		t.Fatalf("expected cached JWKS verify to succeed: %v", err)
	}
	if hits := jwksHits.Load(); hits != 1 {
		t.Fatalf("expected JWKS to be cached (1 fetch), got %d", hits)
	}

	unknownTok := signTestJWT(t, key2, map[string]any{"alg": "RS256", "kid": "unknown-spam-kid"}, validClaims())
	if err := verifier.Verify(context.Background(), unknownTok); err == nil {
		t.Fatal("expected unknown kid during cooldown to fail")
	}
	if hits := jwksHits.Load(); hits != 1 {
		t.Fatalf("expected unknown kid within cooldown not to trigger JWKS refetch, got %d", hits)
	}

	clk.Current = now.Add(31 * time.Second)
	rotated.Store(true)
	tok2 := signTestJWT(t, key2, map[string]any{"alg": "RS256", "kid": "kid-2"}, validClaims())
	if err := verifier.Verify(context.Background(), tok2); err != nil {
		t.Fatalf("expected kid rotation refresh after cooldown to succeed: %v", err)
	}
	if hits := jwksHits.Load(); hits != 2 {
		t.Fatalf("expected single JWKS refresh on new kid (2 fetches), got %d", hits)
	}

	shortIssClaims := validClaims()
	shortIssClaims["iss"] = "accounts.google.com"
	shortIssTok := signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, shortIssClaims)
	if err := verifier.Verify(context.Background(), shortIssTok); err != nil {
		t.Fatalf("expected accounts.google.com issuer to succeed: %v", err)
	}

	rejectCases := []struct {
		name  string
		token string
	}{
		{
			name: "expired_beyond_skew",
			token: func() string {
				c := validClaims()
				c["exp"] = now.Add(-61 * time.Second).Unix()
				return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, c)
			}(),
		},
		{
			name: "future_nbf",
			token: func() string {
				c := validClaims()
				c["nbf"] = now.Add(2 * time.Minute).Unix()
				return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, c)
			}(),
		},
		{
			name: "future_iat",
			token: func() string {
				c := validClaims()
				c["iat"] = now.Add(2 * time.Minute).Unix()
				return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, c)
			}(),
		},
		{
			name: "wrong_audience",
			token: func() string {
				c := validClaims()
				c["aud"] = "https://other.example.com"
				return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, c)
			}(),
		},
		{
			name: "wrong_issuer",
			token: func() string {
				c := validClaims()
				c["iss"] = "https://evil.example.com"
				return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, c)
			}(),
		},
		{
			name: "wrong_email",
			token: func() string {
				c := validClaims()
				c["email"] = "attacker@project.iam.gserviceaccount.com"
				return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, c)
			}(),
		},
		{
			name: "email_not_verified",
			token: func() string {
				c := validClaims()
				c["email_verified"] = false
				return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1"}, c)
			}(),
		},
		{
			name:  "wrong_signature_key",
			token: signTestJWT(t, otherKey, map[string]any{"alg": "RS256", "kid": "kid-1"}, validClaims()),
		},
		{
			name:  "alg_none_attack",
			token: signTestJWT(t, nil, map[string]any{"alg": "none", "kid": "kid-1"}, validClaims()),
		},
		{
			name:  "alg_hs256_attack",
			token: signTestJWT(t, nil, map[string]any{"alg": "HS256", "kid": "kid-1"}, validClaims()),
		},
		{
			name:  "malformed_token",
			token: "not-a-jwt",
		},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := verifier.Verify(context.Background(), tc.token); err == nil {
				t.Fatalf("expected %s to be rejected", tc.name)
			}
		})
	}
}

func TestGoogleOIDCVerifierFailureCooldownAndRecovery(t *testing.T) {
	key1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key1: %v", err)
	}

	var failJWKS atomic.Bool
	var jwksHits atomic.Int32
	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		jwksHits.Add(1)
		if failJWKS.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=600")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{makeJWK("kid-1", &key1.PublicKey)},
		})
	}))
	defer jwksSrv.Close()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	clk := &platform.FixedClock{Current: now}
	verifier := platform.NewGoogleOIDCVerifierWithOptions(
		"https://fuwastudy.example.com/internal/jobs/daily-line-report",
		"scheduler-sa@project.iam.gserviceaccount.com",
		jwksSrv.URL,
		jwksSrv.Client(),
		clk,
	)

	makeToken := func(at time.Time) string {
		return signTestJWT(t, key1, map[string]any{"alg": "RS256", "kid": "kid-1", "typ": "JWT"}, map[string]any{
			"iss":            "https://accounts.google.com",
			"aud":            "https://fuwastudy.example.com/internal/jobs/daily-line-report",
			"email":          "scheduler-sa@project.iam.gserviceaccount.com",
			"email_verified": true,
			"iat":            at.Add(-1 * time.Minute).Unix(),
			"exp":            at.Add(30 * time.Minute).Unix(),
		})
	}

	if err := verifier.Verify(context.Background(), makeToken(clk.Current)); err != nil {
		t.Fatalf("initial verify failed: %v", err)
	}
	if hits := jwksHits.Load(); hits != 1 {
		t.Fatalf("expected 1 initial JWKS fetch, got %d", hits)
	}

	clk.Current = clk.Current.Add(11 * time.Minute)
	failJWKS.Store(true)
	expiredTok := makeToken(clk.Current)
	for i := range 3 {
		if err := verifier.Verify(context.Background(), expiredTok); err == nil {
			t.Fatalf("attempt %d: expected verify to fail while JWKS returns 503", i+1)
		}
	}
	if hits := jwksHits.Load(); hits != 2 {
		t.Fatalf("expected 3 requests during 503 cooldown to issue only 1 JWKS fetch (total 2), got %d", hits)
	}

	failJWKS.Store(false)
	clk.Current = clk.Current.Add(31 * time.Second)
	if err := verifier.Verify(context.Background(), makeToken(clk.Current)); err != nil {
		t.Fatalf("expected verify to recover after failure cooldown: %v", err)
	}
	if hits := jwksHits.Load(); hits != 3 {
		t.Fatalf("expected 1 recovery JWKS fetch (total 3), got %d", hits)
	}

	emptyVerifier := platform.NewGoogleOIDCVerifierWithOptions(
		"https://fuwastudy.example.com/internal/jobs/daily-line-report",
		"scheduler-sa@project.iam.gserviceaccount.com",
		jwksSrv.URL,
		jwksSrv.Client(),
		clk,
	)
	failJWKS.Store(true)
	hitsBeforeEmpty := jwksHits.Load()
	tokEmpty := makeToken(clk.Current)
	for i := range 3 {
		if err := emptyVerifier.Verify(context.Background(), tokEmpty); err == nil {
			t.Fatalf("empty cache attempt %d: expected verify to fail on 503", i+1)
		}
	}
	if got := jwksHits.Load() - hitsBeforeEmpty; got != 1 {
		t.Fatalf("expected empty cache 503 cooldown to limit 3 requests to 1 fetch, got %d", got)
	}
}
