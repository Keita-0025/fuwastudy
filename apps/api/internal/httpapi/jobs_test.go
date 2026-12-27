package httpapi_test

import (
	"bytes"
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
	"path/filepath"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/httpapi"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
)

func buildOIDCServerAndKey(t *testing.T, now time.Time, cfg platform.Config) (*httpapi.Server, *rsa.PrivateKey, func()) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		eBytes := big.NewInt(int64(priv.E)).Bytes()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{{
				"kty": "RSA",
				"use": "sig",
				"alg": "RS256",
				"kid": "k1",
				"n":   base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(eBytes),
			}},
		})
	}))

	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		jwksSrv.Close()
		t.Fatalf("load content: %v", err)
	}
	clk := &platform.FixedClock{Current: now}
	rng := platform.CryptoRandom{}
	cfg.StorageMode = "local"
	cfg.LocalStorageDir = t.TempDir()
	cfg.PublicBaseURL = "https://fuwastudy.example.com"
	storage, err := platform.NewStorage(cfg, clk)
	if err != nil {
		jwksSrv.Close()
		t.Fatalf("storage: %v", err)
	}
	pdcaEngine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, rng)
	analyticsSvc := analytics.NewService(repo, pdcaEngine)
	rewardSvc := reward.NewService(repo, reward.NewMemoryStore(), pdcaEngine, clk, rng)
	famStore := family.NewMemoryStore()
	authSvc := family.NewAuthService(famStore, clk, rng, cfg.DevMode)
	_, err = authSvc.BootstrapAccount(context.Background(), "mom@example.com", "pw-unit-test", "7391", "ひまり")
	if err != nil {
		jwksSrv.Close()
		t.Fatalf("bootstrap: %v", err)
	}
	notifier := &platform.StubNotifier{}
	reportSvc := family.NewReportService(famStore, analyticsSvc, notifier, storage, clk, rng, cfg.PublicBaseURL)

	var verifier platform.OIDCVerifier
	if cfg.CloudSchedulerAudience != "" && cfg.CloudSchedulerServiceAccount != "" {
		verifier = platform.NewGoogleOIDCVerifierWithOptions(
			cfg.CloudSchedulerAudience,
			cfg.CloudSchedulerServiceAccount,
			jwksSrv.URL,
			jwksSrv.Client(),
			clk,
		)
	}

	srv := httpapi.NewServer(httpapi.Dependencies{
		Config:       cfg,
		Clock:        clk,
		DBMode:       "memory",
		Storage:      storage,
		Notifier:     notifier,
		OIDCVerifier: verifier,
		Curriculum:   repo,
		PDCA:         pdcaEngine,
		Analytics:    analyticsSvc,
		Reward:       rewardSvc,
		Auth:         authSvc,
		FamilyReport: reportSvc,
	})
	return srv, priv, jwksSrv.Close
}

func makeSignedOIDCJWT(t *testing.T, priv *rsa.PrivateKey, alg string, claims map[string]any) string {
	t.Helper()
	hRaw, _ := json.Marshal(map[string]any{"alg": alg, "kid": "k1"})
	cRaw, _ := json.Marshal(claims)
	signingInput := base64.RawURLEncoding.EncodeToString(hRaw) + "." + base64.RawURLEncoding.EncodeToString(cRaw)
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

func TestDailyLineReportJobOIDCAndFailClosedAuth(t *testing.T) {
	now := time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC)
	aud := "https://fuwastudy.example.com/internal/jobs/daily-line-report"
	sa := "scheduler@proj.iam.gserviceaccount.com"

	srv, priv, cleanup := buildOIDCServerAndKey(t, now, platform.Config{
		DevMode:                      false,
		InternalJobSecret:            "fallback-secret-123",
		CloudSchedulerAudience:       aud,
		CloudSchedulerServiceAccount: sa,
	})
	defer cleanup()

	validClaims := map[string]any{
		"iss":            "https://accounts.google.com",
		"aud":            aud,
		"email":          sa,
		"email_verified": true,
		"iat":            now.Add(-time.Minute).Unix(),
		"exp":            now.Add(10 * time.Minute).Unix(),
	}

	req := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	req.Header.Set("Authorization", "Bearer "+makeSignedOIDCJWT(t, priv, "RS256", validClaims))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid OIDC job request = %d body=%s", rec.Code, rec.Body.String())
	}
	var jobRes1 family.DailyJobResult
	if err := json.Unmarshal(rec.Body.Bytes(), &jobRes1); err != nil {
		t.Fatalf("decode jobRes1: %v", err)
	}
	if jobRes1.SentCount != 1 || jobRes1.SkippedDuplicateCount != 0 {
		t.Fatalf("unexpected first job result: %+v", jobRes1)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	req2.Header.Set("X-Internal-Job-Secret", "fallback-secret-123")
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("valid secret fallback job request = %d body=%s", rec2.Code, rec2.Body.String())
	}
	var jobRes2 family.DailyJobResult
	_ = json.Unmarshal(rec2.Body.Bytes(), &jobRes2)
	if jobRes2.SentCount != 0 || jobRes2.SkippedDuplicateCount != 1 {
		t.Fatalf("expected second run same day to skip duplicate, got %+v", jobRes2)
	}

	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	badTokens := []struct {
		name  string
		token string
	}{
		{"wrong_sig", makeSignedOIDCJWT(t, otherKey, "RS256", validClaims)},
		{"alg_none", makeSignedOIDCJWT(t, nil, "none", validClaims)},
		{"wrong_aud", makeSignedOIDCJWT(t, priv, "RS256", map[string]any{
			"iss": "https://accounts.google.com", "aud": "https://wrong.example.com", "email": sa, "email_verified": true, "exp": now.Add(time.Hour).Unix(),
		})},
		{"wrong_email", makeSignedOIDCJWT(t, priv, "RS256", map[string]any{
			"iss": "https://accounts.google.com", "aud": aud, "email": "evil@proj.iam.gserviceaccount.com", "email_verified": true, "exp": now.Add(time.Hour).Unix(),
		})},
		{"expired", makeSignedOIDCJWT(t, priv, "RS256", map[string]any{
			"iss": "https://accounts.google.com", "aud": aud, "email": sa, "email_verified": true, "exp": now.Add(-5 * time.Minute).Unix(),
		})},
	}
	for _, tc := range badTokens {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
			r.Header.Set("Authorization", "Bearer "+tc.token)
			w := httptest.NewRecorder()
			srv.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden {
				t.Fatalf("%s expected 403, got %d body=%s", tc.name, w.Code, w.Body.String())
			}
		})
	}

	unauthReq := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	unauthRec := httptest.NewRecorder()
	srv.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("missing auth expected 403, got %d", unauthRec.Code)
	}

	prodNoAuthSrv, _, cleanupNoAuth := buildOIDCServerAndKey(t, now, platform.Config{DevMode: false})
	defer cleanupNoAuth()
	prodReq := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	prodRec := httptest.NewRecorder()
	prodNoAuthSrv.ServeHTTP(prodRec, prodReq)
	if prodRec.Code != http.StatusForbidden {
		t.Fatalf("production with neither OIDC nor secret must fail closed with 403, got %d", prodRec.Code)
	}

	halfCfgSrv, _, cleanupHalfCfg := buildOIDCServerAndKey(t, now, platform.Config{
		DevMode:                false,
		InternalJobSecret:      "secret-ok",
		CloudSchedulerAudience: aud,
	})
	defer cleanupHalfCfg()
	halfReq := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	halfReq.Header.Set("X-Internal-Job-Secret", "secret-ok")
	halfRec := httptest.NewRecorder()
	halfCfgSrv.ServeHTTP(halfRec, halfReq)
	if halfRec.Code != http.StatusForbidden {
		t.Fatalf("half-configured OIDC must fail closed with 403, got %d", halfRec.Code)
	}

	stagedSrv, _, cleanupStaged := buildOIDCServerAndKey(t, now, platform.Config{
		DevMode:           false,
		InternalJobSecret: "staged-secret-only",
	})
	defer cleanupStaged()
	stagedReq := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	stagedReq.Header.Set("Authorization", "Bearer cloud-run-iam-token")
	stagedReq.Header.Set("X-Internal-Job-Secret", "staged-secret-only")
	stagedRec := httptest.NewRecorder()
	stagedSrv.ServeHTTP(stagedRec, stagedReq)
	if stagedRec.Code != http.StatusOK {
		t.Fatalf("staged private Cloud Run migration with secret-only config expected 200, got %d body=%s", stagedRec.Code, stagedRec.Body.String())
	}
}

func TestParentLineReportSettingsEndpoint(t *testing.T) {
	env := newTestEnv(t, time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))

	loginBody, _ := json.Marshal(map[string]string{"email": "mom@example.com", "password": "pw-unit-test"})
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	lockedCookie := rec.Result().Cookies()[0]

	lockedReq := httptest.NewRequest(http.MethodPut, "/api/v1/parent/line-report/settings", bytes.NewBufferString(`{"frequency":"weekdays"}`))
	lockedReq.AddCookie(lockedCookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, lockedReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PUT settings without parent PIN = %d, want 403", rec.Code)
	}

	cookie := loginAndUnlockParent(t, env.srv)

	badReq := httptest.NewRequest(http.MethodPut, "/api/v1/parent/line-report/settings", bytes.NewBufferString(`{"frequency":"hourly"}`))
	badReq.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, badReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid frequency = %d, want 400", rec.Code)
	}

	okReq := httptest.NewRequest(http.MethodPut, "/api/v1/parent/line-report/settings", bytes.NewBufferString(`{"frequency":"weekly"}`))
	okReq.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, okReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT valid frequency = %d body=%s", rec.Code, rec.Body.String())
	}

	prevReq := httptest.NewRequest(http.MethodGet, "/api/v1/parent/line-report/preview", nil)
	prevReq.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, prevReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET preview status = %d", rec.Code)
	}
	var previewResp family.LineReportPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &previewResp); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if previewResp.Frequency != family.LineFrequencyWeekly {
		t.Fatalf("preview frequency = %q, want weekly", previewResp.Frequency)
	}
}
