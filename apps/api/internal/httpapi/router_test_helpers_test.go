package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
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

type testEnv struct {
	srv       *httpapi.Server
	clk       *platform.FixedClock
	famStore  *family.MemoryStore
	jobSecret string
}

func newTestEnv(t *testing.T, start time.Time) *testEnv {
	t.Helper()
	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	clk := &platform.FixedClock{Current: start}
	rng := platform.CryptoRandom{}
	cfg := platform.Config{
		StorageMode:       "local",
		LocalStorageDir:   t.TempDir(),
		PublicBaseURL:     "http://localhost:8080",
		InternalJobSecret: "job-secret-for-unit-test",
		DevMode:           false,
	}
	storage, err := platform.NewStorage(cfg, clk)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	pdcaStore := pdca.NewMemoryStore()
	pdcaEngine := pdca.NewEngine(repo, pdcaStore, clk, rng)
	analyticsSvc := analytics.NewService(repo, pdcaEngine)
	rewardSvc := reward.NewService(repo, reward.NewMemoryStore(), pdcaEngine, clk, rng)
	famStore := family.NewMemoryStore()
	authSvc := family.NewAuthService(famStore, clk, rng, false)
	_, err = authSvc.BootstrapAccount(context.Background(), "mom@example.com", "pw-unit-test", "7391", "ひまり")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	notifier := &platform.StubNotifier{}
	reportSvc := family.NewReportService(famStore, analyticsSvc, notifier, storage, clk, rng, cfg.PublicBaseURL)

	srv := httpapi.NewServer(httpapi.Dependencies{
		Config:       cfg,
		Clock:        clk,
		DBMode:       "memory",
		Storage:      storage,
		Notifier:     notifier,
		Curriculum:   repo,
		PDCA:         pdcaEngine,
		Analytics:    analyticsSvc,
		Reward:       rewardSvc,
		Auth:         authSvc,
		FamilyReport: reportSvc,
	})
	return &testEnv{srv: srv, clk: clk, famStore: famStore, jobSecret: cfg.InternalJobSecret}
}

func newTestServer(t *testing.T) (*httpapi.Server, string) {
	t.Helper()
	env := newTestEnv(t, time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	return env.srv, env.jobSecret
}

func newTestServerWithContentDir(t *testing.T, contentDir string) *httpapi.Server {
	t.Helper()
	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	rng := platform.CryptoRandom{}
	cfg := platform.Config{
		ContentDir:      contentDir,
		StorageMode:     "local",
		LocalStorageDir: t.TempDir(),
		PublicBaseURL:   "http://localhost:8080",
	}
	storage, err := platform.NewStorage(cfg, clk)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	pdcaEngine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, rng)
	analyticsSvc := analytics.NewService(repo, pdcaEngine)
	rewardSvc := reward.NewService(repo, reward.NewMemoryStore(), pdcaEngine, clk, rng)
	famStore := family.NewMemoryStore()
	authSvc := family.NewAuthService(famStore, clk, rng, false)
	notifier := &platform.StubNotifier{}
	return httpapi.NewServer(httpapi.Dependencies{
		Config:       cfg,
		Clock:        clk,
		DBMode:       "memory",
		Storage:      storage,
		Notifier:     notifier,
		Curriculum:   repo,
		PDCA:         pdcaEngine,
		Analytics:    analyticsSvc,
		Reward:       rewardSvc,
		Auth:         authSvc,
		FamilyReport: family.NewReportService(famStore, analyticsSvc, notifier, storage, clk, rng, cfg.PublicBaseURL),
	})
}

func loginAndUnlockParent(t *testing.T, srv *httpapi.Server) *http.Cookie {
	t.Helper()
	loginBody, _ := json.Marshal(map[string]string{"email": "mom@example.com", "password": "pw-unit-test"})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	cookie := rec.Result().Cookies()[0]

	pinBody, _ := json.Marshal(map[string]string{"pin": "7391"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/parent-pin/verify", bytes.NewReader(pinBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PIN verify failed: %d", rec.Code)
	}
	return cookie
}
