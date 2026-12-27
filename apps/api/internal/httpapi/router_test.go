package httpapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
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

func newTestServer(t *testing.T) (*httpapi.Server, string) {
	t.Helper()
	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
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
	pdcaEngine := pdca.NewEngine(repo, pdcaStore, clk)
	analyticsSvc := analytics.NewService(repo, pdcaEngine)
	rewardSvc := reward.NewService(repo, reward.NewMemoryStore(), pdcaEngine, clk)
	famStore := family.NewMemoryStore()
	authSvc := family.NewAuthService(famStore, clk, false)
	_, err = authSvc.BootstrapAccount(context.Background(), "mom@example.com", "pw-unit-test", "7391", "ひまり")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	notifier := &platform.StubNotifier{}
	reportSvc := family.NewReportService(famStore, analyticsSvc, notifier, clk, cfg.PublicBaseURL)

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
	return srv, cfg.InternalJobSecret
}

func TestSecurityAuthPINLockoutAssetsAndSVGBan(t *testing.T) {
	srv, jobSecret := newTestServer(t)

	// Unauthenticated asset access must be rejected (401)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/assets/handwriting/child_primary/a.png", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated asset access, got %d", rec.Code)
	}

	// Login -> HttpOnly cookie
	loginBody, _ := json.Marshal(map[string]string{"email": "mom@example.com", "password": "pw-unit-test"})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	cookie := rec.Result().Cookies()[0]

	// SVG upload via handwriting evaluate must NOT be stored (image_url must remain empty)
	svgDataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg><script>alert(1)</script></svg>"))
	hwBody, _ := json.Marshal(map[string]any{
		"skill_id":       "jp_hira_し",
		"target_char":    "し",
		"guide_mode":     "blank",
		"strokes":        [][][]float64{},
		"image_data_url": svgDataURL,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pdca/handwriting/evaluate", bytes.NewReader(hwBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var hwResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &hwResp)
	if hwResp["image_url"] != "" {
		t.Fatalf("SVG data URL must be rejected, got image_url=%v", hwResp["image_url"])
	}

	// Cross-child asset path must be forbidden (403)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/assets/handwriting/other_child/test.png", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-child asset access, got %d", rec.Code)
	}

	// Parent PIN verify -> access allowed -> manual re-lock -> 403 again
	pinBody, _ := json.Marshal(map[string]string{"pin": "7391"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/parent-pin/verify", bytes.NewReader(pinBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PIN verify failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/analytics", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("parent analytics failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/parent-pin/lock", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("parent lock failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/analytics", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 after parent re-lock, got %d", rec.Code)
	}

	// Internal job secret guard
	jobReq := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	jobReq.Header.Set("X-Internal-Job-Secret", jobSecret)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, jobReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("internal job status = %d", rec.Code)
	}
}
